// The only child of this guard is the window's private HTTP bridge. Keep
// ownership outside the Go runtime so even a wedged bridge can be reaped.
// Never find processes by name, signal a group or touch the task supervisor.
#include <errno.h>
#include <limits.h>
#include <mach-o/dyld.h>
#include <poll.h>
#include <signal.h>
#include <spawn.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/file.h>
#include <sys/wait.h>
#include <time.h>
#include <unistd.h>

extern char **environ;

// Count awake time. On a busy Mac a 50 ms sleep can take much longer,
// so counting wakeups could keep a replacement waiting past its deadline.
static uint64_t awake_ns(void) {
    return clock_gettime_nsec_np(CLOCK_UPTIME_RAW);
}

// A reconnect may overlap the previous bridge's shutdown. A preview and
// an installed app have separate window locks, just like the Swift shell.
static int lock_bridge(pid_t owner) {
    char path[PATH_MAX];
    const char *home = getenv("HOME");
    if (!home || *home != '/') return -1;
    int n = snprintf(path, sizeof path, "%s/Library/Application Support/AgentMessenger/%s",
                     home, LOCAL_PREVIEW ? "bridge-preview.lock" : "bridge.lock");
    if (n < 0 || n >= (int)sizeof path) return -1;
    int fd = open(path, O_CREAT | O_RDWR | O_CLOEXEC | O_NOFOLLOW, 0600);
    if (fd < 0) return -1;
    uint64_t deadline = awake_ns() + 5ULL * 1000000000;
    while (getppid() == owner && awake_ns() < deadline) {
        if (flock(fd, LOCK_EX | LOCK_NB) == 0) return fd;
        if (errno == EINTR) continue;
        if (errno != EWOULDBLOCK) break;
        struct pollfd input = {STDIN_FILENO, POLLIN, 0};
        int ready = poll(&input, 1, 50);
        if (ready > 0 || (ready < 0 && errno != EINTR)) break;
    }
    close(fd);
    return -1;
}

static pid_t launch(char **argv, int input) {
    char path[PATH_MAX], exe[PATH_MAX];
    uint32_t size = sizeof path;
    if (_NSGetExecutablePath(path, &size) != 0 || !realpath(path, exe)) return -1;
    char *name = strrchr(exe, '/');
    if (!name) return -1;
    *name = 0;
    if (strlcat(exe, "/../Resources/kotel", sizeof exe) >= sizeof exe ||
        !realpath(exe, path)) return -1;
    argv[0] = path;
    posix_spawn_file_actions_t actions;
    if (posix_spawn_file_actions_init(&actions) != 0) return -1;
    pid_t child = -1;
    if (posix_spawn_file_actions_adddup2(&actions, input, STDIN_FILENO) != 0 ||
        posix_spawn_file_actions_addclose(&actions, input) != 0 ||
        posix_spawn(&child, path, &actions, NULL, argv, environ) != 0) child = -1;
    posix_spawn_file_actions_destroy(&actions);
    return child;
}

// A successful wait is the only time a PID can be reused. Never signal
// after a successful wait or if we have lost ownership (e.g. ECHILD).
static void exit_if_reaped(pid_t child, int flags) {
    int status;
    pid_t result;
    do { result = waitpid(child, &status, flags); } while (result < 0 && errno == EINTR);
    if (result < 0) exit(1);
    if (result == child) exit(WIFEXITED(status) ? WEXITSTATUS(status) : 1);
}

static void wait_for_exit(pid_t child, int seconds) {
    uint64_t deadline = awake_ns() + seconds * 1000000000ULL;
    while (awake_ns() < deadline) {
        exit_if_reaped(child, WNOHANG);
        usleep(50000);
    }
    exit_if_reaped(child, WNOHANG);
}

int main(int argc, char **argv) {
    if ((argc != 2 && !(argc == 4 && !strcmp(argv[1], "--root"))) ||
        strcmp(argv[argc - 1], "desktop")) return 1;
    pid_t owner = getppid();
    if (owner <= 1 || lock_bridge(owner) < 0) {
        fputs("Не удалось занять канал окна. Повторите подключение.\n", stderr);
        return 1;
    }

    int channel[2];
    if (pipe(channel) || fcntl(channel[1], F_SETFD, FD_CLOEXEC) < 0) return 1;
    if (signal(SIGCHLD, SIG_DFL) == SIG_ERR || getppid() != owner) return 1;
    pid_t child = launch(argv, channel[0]);
    if (child <= 0) return 1;
    close(channel[0]);
    close(STDOUT_FILENO);
    close(STDERR_FILENO);
    signal(SIGPIPE, SIG_IGN);

    // EOF or parent loss only detaches the UI. Only the explicit Quit byte
    // may ask the bridge to stop the client (up to 30s for that round trip).
    int quit = 0;
    for (;;) {
        exit_if_reaped(child, WNOHANG);
        struct pollfd input = {STDIN_FILENO, POLLIN, 0};
        int ready = poll(&input, 1, 1000);
        if (ready < 0 && errno == EINTR) continue;
        if (ready > 0) {
            char b;
            if (read(STDIN_FILENO, &b, 1) == 1 && b == 'Q')
                quit = write(channel[1], &b, 1) == 1;
            break;
        }
        if (ready < 0 || getppid() != owner) break;
    }
    close(channel[1]);
    wait_for_exit(child, quit ? 35 : 2);
    kill(child, SIGTERM);
    wait_for_exit(child, 1);
    kill(child, SIGKILL);
    exit_if_reaped(child, 0);
    return 1;
}

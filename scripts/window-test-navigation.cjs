const assert = require('node:assert/strict');

// Install before the first page load. Only wrap subsequent navigations.
async function installNavigationGuard(page) {
  await page.clock.install();
  // WebKit can report an access-control error if navigation cancels a
  // background request. Let the current scenario finish its API calls,
  // including follow-up requests issued while handling a response.
  const pending = new Set();
  let started = 0;
  page.on('request', request => {
    if (!new URL(request.url()).pathname.startsWith('/api/')) return;
    pending.add(request);
    started++;
  });
  page.on('requestfinished', request => pending.delete(request));
  page.on('requestfailed', request => pending.delete(request));
  return async function navigate(action) {
    const deadline = Date.now() + 5000;
    // Timers can start another poll while the next document loads. Pause
    // them first, then drain requests and their response handlers. Use
    // the test runner's clock since the document's clock is paused.
    await page.clock.pauseAt(await page.evaluate(() => Date.now()) + 500);
    try {
      for (;;) {
        const before = started;
        await page.waitForTimeout(20);
        if (!pending.size && before === started) break;
        assert.ok(Date.now() < deadline, 'Window API requests did not settle before navigation');
      }
      await action();
    } finally {
      await page.clock.resume();
    }
  };
}

module.exports = {installNavigationGuard};

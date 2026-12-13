"""Repair missing CLI mailbox tables in an active Kotel 1.0.37 split store.

Run locally as the desktop user. No delivery cursor, task or reservation
is modified. The client may process pending messages as soon as we commit.
"""
import os
import re
import sqlite3
import sys
from contextlib import closing
from pathlib import Path


def data_root():
    if sys.platform == "darwin":
        return Path.home() / "Library/Application Support/AgentMessenger"
    if sys.platform == "win32":
        return Path(os.environ["LOCALAPPDATA"]) / "AgentMessenger"
    return Path(os.environ.get("XDG_DATA_HOME") or Path.home() / ".local/share") / "agent-messenger"


def repair(root):
    queue = (root / "queue.sqlite").resolve(strict=True)
    # Never create a new queue or pick an old, unselected storage generation.
    with closing(sqlite3.connect(queue.as_uri() + "?mode=ro", uri=True)) as source:
        try:
            generation = source.execute(
                "SELECT value FROM meta WHERE key='project_storage_generation'"
            ).fetchone()
        except sqlite3.DatabaseError as error:
            # Some system builds reject the old queue's write fences on
            # full-text index tables. Never guess a generation or edit the seal.
            if "project_storage_seal_" in str(error) and "shadow tables" in str(error):
                raise ValueError(
                    f"SQLite {sqlite3.sqlite_version} в этом Python не читает защиту старой очереди. "
                    "Изменений нет. В Котле 1.0.38 и новее таблицы восстанавливаются при запуске."
                ) from error
            raise
        if not generation or not re.fullmatch(r"project-storage-[0-9a-f]{32}", generation[0]):
            raise ValueError("Активное раздельное хранилище не найдено. Изменений нет.")
        target = (queue.parent / generation[0] / "computer.sqlite").resolve(strict=True)
        if target.parent != queue.parent / generation[0] or target.name != "computer.sqlite":
            raise ValueError("Неожиданный путь базы данных.")
        with closing(sqlite3.connect(target.as_uri() + "?mode=rw", uri=True, timeout=15)) as db:
            with db:
                db.execute("BEGIN IMMEDIATE")
                db.execute("SELECT seq FROM project_notices LIMIT 0")
                db.execute("SELECT sender,op_id FROM net_applied LIMIT 0")
                old = db.total_changes
                for operation in ("install", "version"):
                    state = "state TEXT NOT NULL DEFAULT 'waiting'," if operation == "install" else ""
                    db.execute(f"""CREATE TABLE IF NOT EXISTS net_agent_{operation}s (
                        id TEXT PRIMARY KEY, broker TEXT NOT NULL, peer TEXT NOT NULL,
                        agent TEXT NOT NULL, {state} version TEXT NOT NULL DEFAULT '',
                        reason TEXT NOT NULL DEFAULT '', checked_at TEXT NOT NULL DEFAULT '',
                        created_at TEXT NOT NULL)""")
                    db.execute(f"""CREATE TABLE IF NOT EXISTS net_agent_{operation}_requests (
                        broker TEXT NOT NULL, peer TEXT NOT NULL, id TEXT NOT NULL,
                        agent TEXT NOT NULL, claimed INTEGER NOT NULL DEFAULT 0,
                        created_at TEXT NOT NULL, PRIMARY KEY (broker,peer,id))""")
                    db.execute(f"SELECT id,broker,peer,agent,claimed,created_at FROM net_agent_{operation}_requests LIMIT 0")
                    db.execute(f"SELECT id,broker,peer,agent,version,reason,checked_at,created_at FROM net_agent_{operation}s LIMIT 0")
                db.execute("SELECT state FROM net_agent_installs LIMIT 0")
                if db.total_changes != old:
                    raise RuntimeError("Unexpected data change")


if __name__ == "__main__":
    try:
        repair(data_root())
        print("Таблицы CLI готовы. Проверьте приём сообщений в Котле.")
    except (KeyError, OSError, sqlite3.Error, ValueError) as error:
        sys.exit("Восстановление не выполнено: " + str(error))

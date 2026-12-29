"""Drive an actual dk terminal with synthetic data and a disposable editor."""
import argparse
import fcntl
import json
import os
from pathlib import Path
import pty
import select
import signal
import struct
import subprocess
import tempfile
import termios
import time

parser = argparse.ArgumentParser()
parser.add_argument("binary", nargs="?", default="bin/dk", type=Path)
parser.add_argument("--scale", action="store_true", help="also import 1,000 generated documents")
args = parser.parse_args()
binary = args.binary.resolve()


def check(root):
    editor = root / "editor"
    editor.write_text("""#!/bin/sh
set -eu
if [ -s "$1" ]; then
    echo '新版正文' >> "$1"
else
    echo '# QueryBeacon' > "$1"
    echo '合成知识' >> "$1"
fi
""")
    editor.chmod(0o700)
    env = dict(os.environ, TERM="xterm-256color", NO_COLOR="1",
               DAYKNOW_HOME=str(root / "library"), EDITOR=str(editor))

    def cli(*argv, content=None):
        result = subprocess.run([binary, *argv, "--json"], cwd=root, env=env, text=True,
                                input=content, stdout=subprocess.PIPE, check=True, timeout=120)
        return json.loads(result.stdout)["data"]

    cli("init")
    cli("space", "create", "demo")
    cli("space", "bind", "demo")
    cli("add", "-", "--default", content="# 通用回复偏好\n使用中文")
    cli("add", "-", "-s", "demo", "--owner", "agent", content="# 自动化回归检查\n测试索引")
    cli("add", "-", "-s", "demo", "--owner", "agent", content="# 导航检查\n测试预览")
    agents = cli("ls", "-s", "demo", "--owner", "agent")
    bodies = {"自动化回归检查": "测试索引", "导航检查": "测试预览"}
    first, second = (bodies[n["title"]] for n in agents)
    if args.scale:
        docs = root / "synthetic"
        docs.mkdir()
        for i in range(1000):
            (docs / f"{i}.md").write_text(f"# 终端验证 {i}\nFixturePage{i}Alpha\n")
        cli("config", "review.mode", "auto")
        cli("import", str(docs), "--default")
        cli("config", "review.mode", "smart")

    master, slave = pty.openpty()

    def resize(width):
        fcntl.ioctl(master, termios.TIOCSWINSZ, struct.pack("HHHH", 24, width, 0, 0))

    resize(120)
    start = time.monotonic()
    proc = subprocess.Popen([binary, "--no-color"], stdin=slave, stdout=slave, stderr=slave,
                            cwd=root, env=env)
    os.close(slave)

    def expect(keys, text, since=None):
        since = since or time.monotonic()
        if keys:
            os.write(master, keys.encode())
        data = bytearray()
        while time.monotonic() - since < 20 and proc.poll() is None:
            if not select.select([master], [], [], 0.5)[0]:
                continue
            data.extend(os.read(master, 32768))
            if text.encode() in data:
                return round((time.monotonic() - since) * 1000, 1)
        raise AssertionError((keys, text, data[-450:]))

    try:
        if args.scale:
            elapsed = expect("", "知识 1001", start)
            expect("/", "搜索 ›")
            latency = expect("FixturePage997Alpha", "终端验证 997")
            print(f"1001 visible notes, startup {elapsed} ms, live query {latency} ms")
            expect("\x1b", "知识 1001")
        else:
            expect("", "通用回复偏好")
        # Send the arrow in the same burst as the transition. Only the
        # right-hand preview contains the body, never the list of titles.
        expect("o\x1b[B", second)
        expect("\x1b[A", first)
        expect("p", "预览 · 全部空间 · 2 篇")
        expect("\x1b[B", "预览 · demo · 2 篇")
        expect("\r\x1b[B", second)
        expect("\x1b[A", first)
        expect("g\x1b[B", second)
        expect("o", "全部归属")
        expect("n", "项目绑定 · demo")
        expect("\r", "打开编辑器")
        expect("\r", "已发布 · demo · 我的")
        expect("/", "搜索 ›")
        expect("\x1b[200~QueryBeacon\x1b[201~", "合成知识")
        expect("\r", "h 历史")
        expect("e", "新版正文")
        expect("h", "版本历史")
        expect("\x1b", "新版正文")
        expect("p", "选择空间")
        expect("\x1b", "搜索")
        resize(54)
        proc.send_signal(signal.SIGWINCH)
        expect("?", "快捷键")
        expect("\x1b", "QueryBeacon")
        notes = cli("ls", "-s", "demo")
        assert len(notes) == 1 and notes[0]["base_revision"] and notes[0]["owner"] == "user"
        expect("a", "归档后按 A")
        expect("yes\r", "已归档 · 按 A")
        expect("A", "Enter 详情 → D 永久删除")
        expect("\r", "D 永久删除  r 恢复")
        expect("D", "永久删除 › 输入 yes")
        expect("\x1b", "QueryBeacon")
        assert cli("ls", "-s", "demo", "--archived")[0]["id"] == notes[0]["id"]
        expect("D", "不可撤销")
        expect("yes\r", "已永久删除")
        os.write(master, b"q")
        assert proc.wait(timeout=5) == 0
        assert not cli("ls", "-s", "demo", "--archived")
        print("Terminal ownership, project binding, editor, search, history, resize and deletion passed")
    finally:
        if proc.poll() is None:
            proc.terminate()
        os.close(master)
        proc.wait(timeout=5)


with tempfile.TemporaryDirectory() as folder:
    check(Path(folder))

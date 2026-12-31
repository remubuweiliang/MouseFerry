"""在临时 Wine 环境中测试真正的安装包。传入新版安装包和可选的 v0.3.2 安装包。"""
import os
from pathlib import Path, PureWindowsPath
import shutil
import subprocess
import sys
import tempfile
import time

KEY = r"HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\MouseFerry"
FILES = {"MouseFerry.exe", "Uninstall.exe", "LICENSE", "THIRD_PARTY_NOTICES.txt"}


def run(root, package, previous):
    prefix = root / "wine"
    env = dict(os.environ, HOME=str(root), WINEPREFIX=str(prefix), WINEARCH="win64",
               WINEDLLOVERRIDES="mscoree,mshtml=", WINEDEBUG="-all")
    for key in ("XDG_CONFIG_HOME", "XDG_CACHE_HOME", "XDG_DATA_HOME"):
        env[key] = str(root / key)

    def command(*args, check=True):
        return subprocess.run(args, env=env, cwd=root, check=check, timeout=90,
                              stdout=subprocess.DEVNULL).returncode

    def wine(*args, **kwargs):
        return command("wine", *args, **kwargs)

    try:
        wine("cmd", "/c", "ver")
        c = prefix / "drive_c"
        d = root / "drive_d"
        d.mkdir()
        (prefix / "dosdevices" / "d:").symlink_to(d)
        shutil.copyfile(package, c / "setup.exe")
        if previous:
            shutil.copyfile(previous, c / "old.exe")
            wine(r"C:\old.exe", "/S")
        else:
            wine(r"C:\setup.exe", "/S")
        [original] = (c / "users").glob("*/AppData/Local/Programs/MouseFerry")
        user = original.parents[3]
        links = [user / "Desktop/MouseFerry.lnk",
                 user / "AppData/Roaming/Microsoft/Windows/Start Menu/Programs/MouseFerry.lnk"]
        settings = user / "AppData/Local/MouseFerry"
        settings.mkdir(exist_ok=True)
        for name in ("settings.json", "identity"):
            (settings / name).write_text("fixture-" + name)
        (original / "personal.txt").write_text("keep")

        def verify(folder, location):
            assert FILES <= {file.name for file in folder.iterdir()}, folder
            wine("reg", "export", KEY, r"C:\state.reg", "/y")
            reg = (c / "state.reg").read_text(encoding="utf-16")
            for name, value in (("InstallLocation", location),
                                ("DisplayIcon", location + r"\MouseFerry.exe"),
                                ("UninstallString", f'"{location}\\Uninstall.exe"')):
                expected = value.replace("\\", "\\\\").replace('"', '\\"')
                assert f'"{name}"="{expected}"' in reg, (name, reg)
            for link in links:
                assert location.encode("utf-16-le") in link.read_bytes(), link
            for name in ("settings.json", "identity"):
                assert (settings / name).read_text() == "fixture-" + name

        default = str(PureWindowsPath("C:/", original.relative_to(c)))
        wine(r"C:\setup.exe", "/S")
        verify(original, default)
        print("PASS default folder and in-place upgrade", flush=True)

        occupied = d / "Occupied"
        occupied.mkdir()
        (occupied / "LICENSE").write_text("personal")
        assert wine(r"C:\setup.exe", "/S", "/D=D:\\Occupied", check=False) != 0
        assert (occupied / "LICENSE").read_text() == "personal"
        assert not (occupied / "MouseFerry.exe").exists()
        if os.getuid() != 0:
            (d / "Locked").mkdir(mode=0o555)
            assert wine(r"C:\setup.exe", "/S", "/D=D:\\Locked", check=False) != 0
        verify(original, default)
        print("PASS rejected destinations preserve prior installation", flush=True)

        if os.getuid() != 0:
            assert links[0].parent.resolve().is_relative_to(root)
            links[0].unlink()
            links[0].parent.chmod(0o555)
        try:
            wine(r"C:\setup.exe", "/S", r"/D=D:\常用工具\MouseFerry")
        finally:
            if os.getuid() != 0:
                links[0].parent.chmod(0o755)
        target = d / "常用工具/MouseFerry"
        assert {file.name for file in original.iterdir()} == {"personal.txt"}
        assert (original / "personal.txt").read_text() == "keep"
        assert (target / "MouseFerry.exe").exists()
        (target / "MouseFerry.exe").unlink()
        wine(r"C:\setup.exe", "/S")
        verify(target, r"D:\常用工具\MouseFerry")
        print("PASS restricted desktop, missing program repair and Unicode folder", flush=True)
        wine("cmd", "/d", "/c", r"C:\setup.exe /S /D=D:\My Tools\Mouse Ferry")
        assert not target.exists()
        target = d / "My Tools/Mouse Ferry"
        verify(target, r"D:\My Tools\Mouse Ferry")
        (target / "mine.txt").write_text("keep")
        wine(r"C:\setup.exe", "/S")
        verify(target, r"D:\My Tools\Mouse Ferry")
        print("PASS cross-drive move, Unicode, spaces and remembered path", flush=True)

        # _?= 让 NSIS 同步执行，避免父进程退出后误判卸载结果。
        stale = c / "Stale"
        stale.mkdir()
        (stale / "MouseFerry.exe").write_text("personal")
        shutil.copyfile(target / "Uninstall.exe", stale / "Uninstall.exe")
        assert wine(r"C:\Stale\Uninstall.exe", "/S", r"_?=C:\Stale", check=False) != 0
        assert (stale / "MouseFerry.exe").read_text() == "personal"
        verify(target, r"D:\My Tools\Mouse Ferry")
        wine(r"D:\My Tools\Mouse Ferry\Uninstall.exe", "/S")
        until = time.monotonic() + 12
        while any(link.exists() for link in links) and time.monotonic() < until:
            time.sleep(0.1)
        assert not any(link.exists() for link in links)
        assert wine("reg", "query", KEY, check=False) != 0
        assert {file.name for file in target.iterdir()} == {"mine.txt"}
        assert (target / "mine.txt").read_text() == "keep"
        for name in ("settings.json", "identity"):
            assert (settings / name).read_text() == "fixture-" + name
        print("PASS stale uninstaller, shortcut cleanup and data retention")
    finally:
        command("wineserver", "-k", check=False)
        command("wineserver", "-w", check=False)


if __name__ == "__main__":
    if not __debug__ or sys.platform != "linux" or len(sys.argv) not in (2, 3):
        sys.exit("Linux: python3 tests/installer.py setup.exe [previous.exe]")
    with tempfile.TemporaryDirectory(prefix="mouseferry-test-") as temp:
        run(Path(temp), Path(sys.argv[1]), Path(sys.argv[2]) if len(sys.argv) == 3 else None)

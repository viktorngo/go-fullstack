#!/usr/bin/env python3
"""Small stdio MCP source reader; no shell, writes, or gopls proxy."""
import argparse
import fnmatch
import json
import os
from pathlib import Path
import shutil
import stat
import subprocess
import sys

MAX_BYTES = 1024 * 1024
EXCLUDED = {".git", ".cache", "node_modules", "vendor", "__pycache__",
            ".aws", ".ssh", ".gnupg", ".docker", ".secret", ".secrets", "secrets"}
CREDENTIAL_FILES = {".netrc", ".npmrc", ".pypirc", ".git-credentials",
                    ".envrc", ".env", "credentials", "secret", "id_ed25519", "id_rsa"}
CREDENTIAL_SUFFIXES = {".env", ".key", ".pem", ".p12", ".pfx", ".jks", ".kdbx", ".cert"}


def allowed(relative):
    return bool(relative.parts) and not relative.is_absolute() and all(
        name not in EXCLUDED and name not in CREDENTIAL_FILES and name != ".."
        and not name.startswith((".env.", "credentials.", "secret.", "secrets."))
        and Path(name).suffix not in CREDENTIAL_SUFFIXES
        for name in map(str.lower, relative.parts)
    )


class SourceReader:
    def __init__(self, root):
        self.root = Path(root).resolve(strict=True)
        self.git = shutil.which("git")
        self.git_env = {key: value for key, value in os.environ.items()
                        if key not in {"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR"}}
        if self.git:
            result = self.run_git("rev-parse", "--is-inside-work-tree", check=False)
            if result.returncode != 0 and (self.root / ".git").exists():
                result.check_returncode()
            if result.stdout.strip() != b"true":
                self.git = None

    def run_git(self, *args, check=True):
        return subprocess.run([self.git, "-c", "core.fsmonitor=false", "--literal-pathspecs",
                               "-C", str(self.root), *args],
                              env=self.git_env, capture_output=True, check=check, timeout=5)

    def git_files(self, pattern):
        result = self.run_git("ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", pattern)
        return sorted({Path(os.fsdecode(name)) for name in result.stdout.split(b"\0") if name})

    def path(self, name):
        relative = (self.root / name).relative_to(self.root)
        self.check_path(relative)
        resolved = (self.root / relative).resolve(strict=True).relative_to(self.root)
        if resolved != relative:
            self.check_path(resolved)
        return resolved

    def check_path(self, relative):
        if not allowed(relative) or (self.git and relative not in self.git_files(relative.as_posix())):
            raise ValueError("file is outside the source reader's allowed scope")

    def read_text(self, relative):
        # Open each path component without following links, including links
        # introduced after a Git listing. Nonblocking open also avoids FIFOs.
        directory_flags = os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW
        directory = os.open(self.root, directory_flags)
        try:
            for part in relative.parts[:-1]:
                child = os.open(part, directory_flags, dir_fd=directory)
                os.close(directory)
                directory = child
            fd = os.open(relative.name, os.O_RDONLY | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=directory)
        finally:
            os.close(directory)
        with os.fdopen(fd, "rb") as handle:
            info = os.fstat(handle.fileno())
            if not stat.S_ISREG(info.st_mode):
                raise ValueError("only regular source files can be read")
            if info.st_size > MAX_BYTES:
                raise ValueError("file exceeds 1 MiB limit")
            data = handle.read(MAX_BYTES + 1)
        if len(data) > MAX_BYTES:
            raise ValueError("file exceeds 1 MiB limit")
        return data.decode("utf-8")

    def walk_files(self):
        for directory, dirs, files in os.walk(self.root, followlinks=False):
            relative = Path(directory).relative_to(self.root)
            dirs[:] = sorted(d for d in dirs if allowed(relative / d) and not Path(directory, d).is_symlink())
            for name in sorted(files):
                yield relative / name

    def files(self):
        candidates = self.git_files(".") if self.git else self.walk_files()
        count = 0
        for relative in candidates:
            path = self.root / relative
            if not allowed(relative) or not path.is_file() or path.resolve() != path:
                continue
            count += 1
            if count > 10000:
                raise ValueError("file limit reached; narrow the project root")
            yield relative

    def call(self, name, args):
        if name == "read_file":
            path = self.path(args["path"])
            offset, limit = args.get("offset", 1), args.get("limit", 240)
            if not isinstance(offset, int) or not isinstance(limit, int) or offset < 1 or not 1 <= limit <= 1000:
                raise ValueError("offset >= 1 and 1 <= limit <= 1000 required")
            lines = self.read_text(path).splitlines()
            return {"path": str(self.root / path), "total_lines": len(lines), "lines": [
                {"line": i + 1, "text": text} for i, text in enumerate(lines)
                if offset <= i + 1 < offset + limit]}
        if name not in {"find_files", "search_text"}:
            raise ValueError("unknown read-only tool")
        pattern = args.get("pattern", "*")
        query = args.get("query")
        if name == "search_text" and (not isinstance(query, str) or not query):
            raise ValueError("nonempty literal query required")
        results = []
        for path in self.files():
            relative = path.as_posix()
            matches = fnmatch.fnmatchcase(relative, pattern)
            if pattern.startswith("**/"):
                matches = matches or fnmatch.fnmatchcase(relative, pattern[3:])
            if not matches:
                continue
            if name == "find_files":
                results.append(relative)
            else:
                try:
                    data = self.read_text(path)
                    if "\x00" in data:
                        continue
                    for i, line in enumerate(data.splitlines(), 1):
                        if query in line:
                            results.append({"path": relative, "line": i, "text": line[:1000]})
                            if len(results) >= 200:
                                break
                except (ValueError, OSError):
                    continue
            if len(results) >= 200:
                return {"results": results[:200], "truncated": True}
        return {"results": results, "truncated": False}


TOOLS = [
    {"name": "read_file", "description": "Read numbered text lines from a file inside the project root. No command execution or writes.",
     "inputSchema": {"type": "object", "properties": {"path": {"type": "string"}, "offset": {"type": "integer"}, "limit": {"type": "integer"}}, "required": ["path"], "additionalProperties": False}},
    {"name": "find_files", "description": "Find project-relative files matching a glob. Results are bounded and report truncation.",
     "inputSchema": {"type": "object", "properties": {"pattern": {"type": "string"}}, "additionalProperties": False}},
    {"name": "search_text", "description": "Find literal text in bounded project files. This is text search, not semantic references.",
     "inputSchema": {"type": "object", "properties": {"query": {"type": "string"}, "pattern": {"type": "string"}}, "required": ["query"], "additionalProperties": False}},
]
for tool in TOOLS:
    tool["annotations"] = {"readOnlyHint": True, "destructiveHint": False, "openWorldHint": False}


def serve(reader):
    for line in sys.stdin:
        try:
            request = json.loads(line)
        except json.JSONDecodeError:
            print(json.dumps({"jsonrpc": "2.0", "id": None, "error": {"code": -32700, "message": "Invalid JSON"}}), flush=True)
            continue
        if not isinstance(request, dict):
            continue
        if "id" not in request:
            continue
        response = {"jsonrpc": "2.0", "id": request["id"]}
        method = request.get("method")
        if method == "initialize":
            version = request.get("params", {}).get("protocolVersion", "2024-11-05")
            response["result"] = {"protocolVersion": version, "capabilities": {"tools": {}}, "serverInfo": {"name": "agent-harness-source", "version": "0.1.0"}}
        elif method == "ping":
            response["result"] = {}
        elif method == "tools/list":
            response["result"] = {"tools": TOOLS}
        elif method == "tools/call":
            params = request.get("params", {})
            try:
                result = reader.call(params["name"], params.get("arguments", {}))
                response["result"] = {"content": [{"type": "text", "text": json.dumps(result, ensure_ascii=False)}]}
            except (ValueError, KeyError, TypeError, OSError, RuntimeError, subprocess.SubprocessError) as error:
                response["result"] = {"isError": True, "content": [{"type": "text", "text": str(error)}]}
        else:
            response["error"] = {"code": -32601, "message": "Method not found"}
        print(json.dumps(response, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path.cwd())
    serve(SourceReader(parser.parse_args().root))

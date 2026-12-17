#!/usr/bin/env python3
"""Small stdio MCP source reader; no shell, writes, or gopls proxy."""
import argparse
import fnmatch
import json
from pathlib import Path
import sys

MAX_BYTES = 1024 * 1024
EXCLUDED = {".git", ".cache", "node_modules", "vendor"}


class SourceReader:
    def __init__(self, root):
        self.root = Path(root).resolve(strict=True)

    def path(self, name):
        value = Path(name)
        candidate = (self.root / value).resolve(strict=True)
        candidate.relative_to(self.root)
        return candidate

    def files(self):
        # Do not follow directory symlinks or scan dependency/cache trees.
        import os
        count = 0
        for directory, dirs, files in os.walk(self.root, followlinks=False):
            dirs[:] = sorted(d for d in dirs if d not in EXCLUDED and not Path(directory, d).is_symlink())
            for name in sorted(files):
                path = Path(directory, name)
                if path.is_symlink():
                    continue
                count += 1
                if count > 10000:
                    raise ValueError("file limit reached; narrow the project root")
                yield path

    def call(self, name, args):
        if name == "read_file":
            path = self.path(args["path"])
            if path.stat().st_size > MAX_BYTES:
                raise ValueError("file exceeds 1 MiB limit")
            offset, limit = args.get("offset", 1), args.get("limit", 240)
            if not isinstance(offset, int) or not isinstance(limit, int) or offset < 1 or not 1 <= limit <= 1000:
                raise ValueError("offset >= 1 and 1 <= limit <= 1000 required")
            lines = path.read_text().splitlines()
            return {"path": str(path), "total_lines": len(lines), "lines": [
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
            relative = path.relative_to(self.root).as_posix()
            matches = fnmatch.fnmatchcase(relative, pattern)
            if pattern.startswith("**/"):
                matches = matches or fnmatch.fnmatchcase(relative, pattern[3:])
            if not matches:
                continue
            if name == "find_files":
                results.append(relative)
            elif path.stat().st_size <= MAX_BYTES:
                try:
                    data = path.read_text()
                    if "\x00" in data:
                        continue
                    for i, line in enumerate(data.splitlines(), 1):
                        if query in line:
                            results.append({"path": relative, "line": i, "text": line[:1000]})
                            if len(results) >= 200:
                                break
                except (UnicodeError, OSError):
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
            response["result"] = {"protocolVersion": version, "capabilities": {"tools": {}}, "serverInfo": {"name": "ghk-source", "version": "0.1.0"}}
        elif method == "ping":
            response["result"] = {}
        elif method == "tools/list":
            response["result"] = {"tools": TOOLS}
        elif method == "tools/call":
            params = request.get("params", {})
            try:
                result = reader.call(params["name"], params.get("arguments", {}))
                response["result"] = {"content": [{"type": "text", "text": json.dumps(result, ensure_ascii=False)}]}
            except (ValueError, KeyError, TypeError, OSError, UnicodeError) as error:
                response["result"] = {"isError": True, "content": [{"type": "text", "text": str(error)}]}
        else:
            response["error"] = {"code": -32601, "message": "Method not found"}
        print(json.dumps(response, ensure_ascii=False), flush=True)


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--root", type=Path, default=Path.cwd())
    serve(SourceReader(parser.parse_args().root))

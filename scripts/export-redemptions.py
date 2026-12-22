#!/usr/bin/env python3
"""导出卡密为 Excel 可直接打开的 CSV（W2 交付，纯 Python3 标准库）。

通过管理员 HTTP API 分页拉取卡密，输出带 UTF-8 BOM 的 CSV，避免 Excel 打开中文乱码。

用法示例：
  python3 scripts/export-redemptions.py \
      --base-url http://127.0.0.1:3000 \
      --username admin --password 'AdminPass123!' \
      --name 春节充值包 --status enabled --out redemptions.csv

密码也可通过环境变量传入（更安全）：
  export CGCODE_ADMIN_PASSWORD='AdminPass123!'
  python3 scripts/export-redemptions.py --username admin --password-env CGCODE_ADMIN_PASSWORD ...
"""

import argparse
import csv
import datetime
import http.cookiejar
import json
import os
import sys
import urllib.error
import urllib.request

DEFAULT_BASE_URL = "http://127.0.0.1:3000"
REQUEST_TIMEOUT = 15
PAGE_SIZE = 100

# 与 model/redemption.go 中状态常量保持一致。
STATUS_ENABLED = 1
STATUS_DISABLED = 2
STATUS_USED = 3

STATUS_LABELS = {
    STATUS_ENABLED: "未使用",
    STATUS_DISABLED: "已禁用",
    STATUS_USED: "已使用",
}

# 命令行状态参数 → 后端 search 接口 status 查询值。
STATUS_QUERY_VALUES = {
    "enabled": str(STATUS_ENABLED),
    "used": str(STATUS_USED),
    "disabled": str(STATUS_DISABLED),
    "all": "",
}


class ApiError(Exception):
    """业务或 HTTP 层面的可预期错误。"""


class AdminClient:
    """带 CookieJar 与 New-Api-User 头的管理员 JSON 客户端。"""

    def __init__(self, base_url: str):
        self.base_url = base_url.rstrip("/")
        self.cookie_jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(self.cookie_jar)
        )
        self.user_id = None
        self.access_token = None

    def request(self, method: str, path: str, body=None):
        url = self.base_url + path
        data = None
        headers = {"Accept": "application/json"}
        if body is not None:
            data = json.dumps(body, ensure_ascii=False).encode("utf-8")
            headers["Content-Type"] = "application/json"
        if self.user_id is not None:
            headers["New-Api-User"] = str(self.user_id)
        if self.access_token:
            headers["Authorization"] = "Bearer " + self.access_token

        req = urllib.request.Request(url, data=data, headers=headers, method=method)
        try:
            resp = self.opener.open(req, timeout=REQUEST_TIMEOUT)
        except urllib.error.HTTPError as exc:
            raw = exc.read().decode("utf-8", errors="replace")
            raise ApiError(f"HTTP {exc.code} {path}: {raw.strip()[:300]}") from exc
        except urllib.error.URLError as exc:
            raise ApiError(f"网络请求失败 {path}: {exc.reason}") from exc

        raw = resp.read().decode("utf-8", errors="replace")
        if not raw.strip():
            return {}
        try:
            payload = json.loads(raw)
        except json.JSONDecodeError as exc:
            raise ApiError(f"响应不是合法 JSON {path}: {raw.strip()[:200]}") from exc
        if not payload.get("success", False):
            raise ApiError(f"接口返回失败 {path}: {payload.get('message') or payload}")
        return payload

    def login(self, username: str, password: str) -> None:
        resp = self.request(
            "POST",
            "/api/user/login",
            body={"username": username, "password": password},
        )
        data = resp.get("data") or {}
        # 兼容两种响应结构：data.id 或 data.user.id。
        user_id = data.get("id") or (data.get("user") or {}).get("id")
        if not user_id:
            raise ApiError("登录响应中未包含管理员用户 ID")
        self.user_id = int(user_id)
        self.access_token = data.get("access_token") or ""

    def list_redemptions(self, name: str, status_query: str):
        """分页拉取全部命中的卡密，返回列表（字典）。"""
        rows = []
        page = 1
        while True:
            query = [f"p={page}", f"page_size={PAGE_SIZE}"]
            if name:
                query.append(f"keyword={urllib.request.quote(name)}")
            if status_query:
                query.append(f"status={urllib.request.quote(status_query)}")
            suffix = "search" if name or status_query else ""
            path = f"/api/redemption/{suffix}?{'&'.join(query)}"
            resp = self.request("GET", path)
            data = resp.get("data") or {}
            items = data.get("items") or []
            rows.extend(items)
            total = int(data.get("total") or 0)
            if len(items) < PAGE_SIZE or len(rows) >= total:
                break
            page += 1
        return rows


def format_timestamp(ts) -> str:
    """时间戳格式化为本地可读时间；0 / 空 返回“不过期”语义占位。"""
    try:
        ts = int(ts or 0)
    except (TypeError, ValueError):
        return ""
    if ts <= 0:
        return "不过期"
    return datetime.datetime.fromtimestamp(ts).strftime("%Y-%m-%d %H:%M:%S")


def status_label(status) -> str:
    try:
        return STATUS_LABELS.get(int(status), f"未知({status})")
    except (TypeError, ValueError):
        return f"未知({status})"


def parse_args(argv=None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="导出卡密 CSV（纯标准库）")
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL, help="站点基础地址")
    parser.add_argument("--username", required=True, help="管理员用户名")
    parser.add_argument("--password", default="", help="管理员密码（与 --password-env 二选一）")
    parser.add_argument(
        "--password-env",
        default="",
        help="读取管理员密码的环境变量名（与 --password 二选一，更安全）",
    )
    parser.add_argument("--name", default="", help="只导出指定批次名称的卡密（可选）")
    parser.add_argument(
        "--status",
        default="enabled",
        choices=["enabled", "used", "disabled", "all"],
        help="卡密状态过滤，默认 enabled（未使用）",
    )
    parser.add_argument("--out", required=True, help="CSV 输出路径（必填）")
    return parser.parse_args(argv)


def resolve_password(args) -> str:
    if args.password:
        return args.password
    if args.password_env:
        env_value = os.environ.get(args.password_env, "")
        if not env_value:
            raise ApiError(f"环境变量 {args.password_env} 未设置或为空")
        return env_value
    raise ApiError("必须通过 --password 或 --password-env 提供管理员密码")


def main(argv=None) -> int:
    args = parse_args(argv)
    try:
        password = resolve_password(args)
        client = AdminClient(args.base_url)
        client.login(args.username, password)

        status_query = STATUS_QUERY_VALUES[args.status]
        rows = client.list_redemptions(args.name.strip(), status_query)

        out_path = os.path.abspath(args.out)
        os.makedirs(os.path.dirname(out_path) or ".", exist_ok=True)
        # utf-8-sig 写入 BOM，Excel 直接打开中文不乱码。
        with open(out_path, "w", encoding="utf-8-sig", newline="") as f:
            writer = csv.writer(f)
            writer.writerow(
                ["记录ID", "卡密", "名称", "额度", "状态", "过期时间", "创建时间", "使用用户ID"]
            )
            for row in rows:
                writer.writerow(
                    [
                        row.get("id", ""),
                        row.get("key", ""),
                        row.get("name", ""),
                        row.get("quota", ""),
                        status_label(row.get("status")),
                        format_timestamp(row.get("expired_time")),
                        format_timestamp(row.get("created_time")),
                        row.get("used_user_id", "") or "",
                    ]
                )

        print(f"导出完成：{len(rows)} 条卡密 → {out_path}")
        return 0
    except ApiError as exc:
        print(f"[失败] {exc}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())

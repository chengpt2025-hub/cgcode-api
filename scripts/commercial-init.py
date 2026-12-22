#!/usr/bin/env python3
"""cgcode API 商业站点初始化脚本（W2 交付，契约第 4 节）。

幂等：重复运行安全，不会覆盖已有订单，也不会清空已有密钥。
仅使用 Python3 标准库，服务器 / 容器内无需 pip 安装任何依赖。

流程：
  1. 探活 GET /api/status（最多等待 60 秒，兼容容器刚启动）；
  2. GET /api/setup 判断是否已初始化，未初始化则 POST /api/setup 创建管理员；
  3. POST /api/user/login 登录，保存会话 Cookie 与管理员 ID；
  4. POST /api/option/payment_compliance 开启卡密 / 支付 / 订阅合规开关；
  5. PUT /api/option/ 写入商业安全默认选项；
  6. 若提供易支付三参数，则写入 PayAddress / EpayId / EpayKey 与干净的 PayMethods；
  7. GET /api/user/topup/info 校验合规开关与卡密兑换已开启，打印中文摘要。

退出码：0 成功；非 0 失败（错误原因打印到 stderr）。
"""

import argparse
import http.cookiejar
import json
import sys
import time
import urllib.error
import urllib.request

DEFAULT_BASE_URL = "http://127.0.0.1:3000"
REQUEST_TIMEOUT = 15
STATUS_RETRY_SECONDS = 60
STATUS_RETRY_INTERVAL = 2


class ApiError(Exception):
    """业务或 HTTP 层面的可预期错误，消息面向运维人员阅读。"""


class CommercialClient:
    """带 CookieJar 与 New-Api-User 头的极简 JSON 客户端。"""

    def __init__(self, base_url: str):
        self.base_url = base_url.rstrip("/")
        self.cookie_jar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(self.cookie_jar)
        )
        self.user_id = None
        self.access_token = None

    def request(self, method: str, path: str, body=None, expect_success: bool = True):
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

        if expect_success and not payload.get("success", False):
            raise ApiError(f"接口返回失败 {path}: {payload.get('message') or payload}")
        return payload

    def wait_for_status(self) -> None:
        """探活 /api/status，最多等待 STATUS_RETRY_SECONDS 秒。"""
        deadline = time.monotonic() + STATUS_RETRY_SECONDS
        last_error = None
        while time.monotonic() < deadline:
            try:
                self.request("GET", "/api/status")
                return
            except ApiError as exc:
                last_error = exc
                time.sleep(STATUS_RETRY_INTERVAL)
        raise ApiError(f"等待服务就绪超时（{STATUS_RETRY_SECONDS}s）: {last_error}")

    def setup_if_needed(self, username: str, password: str) -> None:
        resp = self.request("GET", "/api/setup")
        data = resp.get("data") or {}
        if data.get("status"):
            return
        body = {
            "username": username,
            "password": password,
            "confirmPassword": password,
            "SelfUseModeEnabled": False,
            "DemoSiteEnabled": False,
        }
        self.request("POST", "/api/setup", body=body)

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

    def confirm_compliance(self) -> None:
        try:
            self.request(
                "POST",
                "/api/option/payment_compliance",
                body={"confirmed": True},
            )
        except ApiError as exc:
            # 已确认过合规时接口可能返回提示，记录后继续，最终以 topup/info 校验为准。
            print(f"[警告] 合规开关确认接口提示：{exc}", file=sys.stderr)

    def put_option(self, key: str, value) -> None:
        self.request("PUT", "/api/option/", body={"key": key, "value": value})

    def configure_epay(self, address: str, epay_id: str, epay_key: str) -> None:
        pay_methods = json.dumps(
            [
                {"name": "支付宝", "icon": "SiAlipay", "type": "alipay"},
                {"name": "微信", "icon": "SiWechat", "type": "wxpay"},
            ],
            ensure_ascii=False,
        )
        self.put_option("PayAddress", address.rstrip("/"))
        self.put_option("EpayId", epay_id)
        self.put_option("EpayKey", epay_key)
        self.put_option("PayMethods", pay_methods)

    def topup_info(self) -> dict:
        resp = self.request("GET", "/api/user/topup/info")
        return resp.get("data") or {}


def parse_args(argv=None) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="cgcode API 商业站点幂等初始化脚本（纯标准库）"
    )
    parser.add_argument("--base-url", default=DEFAULT_BASE_URL, help="站点基础地址")
    parser.add_argument("--username", required=True, help="管理员用户名")
    parser.add_argument("--password", required=True, help="管理员密码")
    parser.add_argument("--site-name", default="cgcode API", help="站点展示名")
    parser.add_argument("--epay-address", default="", help="易支付网关地址（可选）")
    parser.add_argument("--epay-id", default="", help="易支付商户 PID（可选）")
    parser.add_argument("--epay-key", default="", help="易支付商户密钥（可选）")
    return parser.parse_args(argv)


def main(argv=None) -> int:
    args = parse_args(argv)
    epay_configured = all(
        item.strip()
        for item in (args.epay_address, args.epay_id, args.epay_key)
    )
    if any(
        item.strip()
        for item in (args.epay_address, args.epay_id, args.epay_key)
    ) and not epay_configured:
        print("[错误] 易支付参数需三项同时提供（地址 / 商户 ID / 密钥），缺一不可。", file=sys.stderr)
        return 2

    client = CommercialClient(args.base_url)

    try:
        client.wait_for_status()
        client.setup_if_needed(args.username, args.password)
        client.login(args.username, args.password)
        client.confirm_compliance()

        # 商业安全默认选项（值统一以字符串提交，后端自动转换）。
        client.put_option("SelfUseModeEnabled", "false")
        client.put_option("DemoSiteEnabled", "false")
        client.put_option("RegisterEnabled", "true")
        client.put_option("PasswordRegisterEnabled", "true")
        client.put_option("QuotaForNewUser", "0")
        # 不默认开启邮箱验证：未配置 SMTP 时强开会把客户注册卡死。
        client.put_option("EmailVerificationEnabled", "false")
        client.put_option("SystemName", args.site_name)

        if epay_configured:
            client.configure_epay(args.epay_address, args.epay_id, args.epay_key)

        info = client.topup_info()
        if not info.get("payment_compliance_confirmed"):
            raise ApiError("校验失败：合规开关未开启（payment_compliance_confirmed=false）")
        if not info.get("enable_redemption"):
            raise ApiError("校验失败：卡密兑换未开启（enable_redemption=false）")

        online_topup = bool(info.get("enable_online_topup"))
        if epay_configured and not online_topup:
            print(
                "[警告] 已提供易支付参数，但 enable_online_topup=false；"
                "请检查网关地址 / 商户 ID / 密钥与支付方式配置是否生效。",
                file=sys.stderr,
            )
    except ApiError as exc:
        print(f"[失败] {exc}", file=sys.stderr)
        return 1

    print("=" * 48)
    print("cgcode API 商业初始化完成")
    print(f"  站点名称：{args.site_name}")
    print(f"  管理员：{args.username}")
    print("  卡密兑换：已开启")
    if epay_configured:
        print(f"  在线支付：{'已开启' if online_topup else '未开启（见上方警告）'}")
        print(f"  易支付商户 PID：{args.epay_id}")
        print("  易支付商户密钥：******")
    else:
        print("  在线支付：未配置（仅卡密模式）")
    print("=" * 48)
    return 0


if __name__ == "__main__":
    sys.exit(main())

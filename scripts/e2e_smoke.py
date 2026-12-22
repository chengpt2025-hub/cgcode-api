#!/usr/bin/env python3
"""
cgcode API 端到端商业闭环冒烟测试（纯 Python3 标准库）。

不 mock 后端本身：真实拉起编译好的后端二进制，只在本地起一个假 OpenAI 上游
（ThreadingHTTPServer）模拟模型服务商。覆盖流程：

  服务就绪 → 初始化管理员 → 合规开关 → 商业基础选项 → 添加加密渠道
  → 生成卡密 → 新用户注册 / 零额度 → 卡密兑换充值 → 防重放校验
  → 创建令牌 → 非流式调用扣费 → 流式调用 → 零额度用户被拦截

用法：
  python3 scripts/e2e_smoke.py --binary ./cgcode-api-local --port 39104
  python3 scripts/e2e_smoke.py --binary ./bin --port 39199 --workdir ./.e2e-work --keep-workdir
"""

import argparse
import http.cookiejar
import json
import os
import secrets
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import time
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

# -----------------------------------------------------------------------------
# 常量
# -----------------------------------------------------------------------------
MOCK_UPSTREAM_KEY = "sk-mock-upstream-secret-key-123456"
TEST_MODEL = "gpt-4o-mini"
UNIT_QUOTA = 500_000  # common.QuotaPerUnit，$1 额度
ADMIN_USERNAME = "admin"
STREAM_CONTENT_A = "cgcode"
STREAM_CONTENT_B = "ok"
MOCK_NONSTREAM_TEXT = "cgcode-e2e-ok"


# -----------------------------------------------------------------------------
# 基础 HTTP 客户端（带 CookieJar，自动携带会话 Cookie）
# -----------------------------------------------------------------------------
class ApiClient:
    """带会话 Cookie 与 New-Api-User 头的后台 / 用户 API 客户端。"""

    def __init__(self, base_url: str):
        self.base = base_url.rstrip("/")
        self.cookiejar = http.cookiejar.CookieJar()
        self.opener = urllib.request.build_opener(
            urllib.request.HTTPCookieProcessor(self.cookiejar)
        )
        self.user_id: int | None = None
        self.access_token: str | None = None

    def request(self, method: str, path: str, body=None, headers=None):
        url = self.base + path
        payload = None
        req_headers = {"Accept": "application/json"}
        if body is not None:
            payload = json.dumps(body).encode("utf-8")
            req_headers["Content-Type"] = "application/json"
        if self.access_token:
            req_headers["Authorization"] = "Bearer " + self.access_token
        if self.user_id is not None:
            req_headers["New-Api-User"] = str(self.user_id)
        if headers:
            req_headers.update(headers)
        req = urllib.request.Request(
            url, data=payload, headers=req_headers, method=method
        )
        status = 0
        raw = b""
        try:
            resp = self.opener.open(req, timeout=20)
            status = resp.status
            raw = resp.read()
        except urllib.error.HTTPError as exc:
            status = exc.code
            raw = exc.read()
        except urllib.error.URLError as exc:
            raise RuntimeError(f"请求 {method} {path} 网络错误: {exc}") from exc

        text = raw.decode("utf-8", errors="replace")
        parsed = None
        if text:
            try:
                parsed = json.loads(text)
            except json.JSONDecodeError:
                parsed = {"_raw": text}
        return status, parsed

    def get(self, path, headers=None):
        return self.request("GET", path, headers=headers)

    def post(self, path, body=None, headers=None):
        return self.request("POST", path, body=body, headers=headers)

    def put(self, path, body=None, headers=None):
        return self.request("PUT", path, body=body, headers=headers)


def random_password() -> str:
    alphabet = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnpqrstuvwxyz23456789"
    return "".join(secrets.choice(alphabet) for _ in range(12))


def random_username(prefix: str) -> str:
    return prefix + secrets.token_hex(4)


def assert_ok(cond: bool, message: str):
    if not cond:
        raise AssertionError(message)


# -----------------------------------------------------------------------------
# 假上游模型服务（记录请求、校验渠道 Key 透传）
# -----------------------------------------------------------------------------
class MockUpstream(BaseHTTPRequestHandler):
    hits: list[dict] = []
    lock = threading.Lock()

    def log_message(self, *args):  # 静默访问日志
        pass

    def _record(self, auth: str, body: dict):
        with self.lock:
            self.hits.append({"auth": auth, "body": body})

    def do_POST(self):
        length = int(self.headers.get("Content-Length", 0) or 0)
        raw = self.rfile.read(length) if length else b"{}"
        try:
            body = json.loads(raw.decode("utf-8") or "{}")
        except json.JSONDecodeError:
            body = {}
        auth = self.headers.get("Authorization", "")
        self._record(auth, body)

        if "/v1/chat/completions" not in self.path:
            self.send_response(404)
            self.end_headers()
            return

        if body.get("stream"):
            self._serve_stream()
        else:
            self._serve_non_stream()

    def _serve_non_stream(self):
        payload = {
            "id": "chatcmpl-e2e",
            "object": "chat.completion",
            "created": 1700000000,
            "model": TEST_MODEL,
            "choices": [
                {
                    "index": 0,
                    "message": {"role": "assistant", "content": MOCK_NONSTREAM_TEXT},
                    "finish_reason": "stop",
                }
            ],
            "usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
        }
        data = json.dumps(payload).encode("utf-8")
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def _serve_stream(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache")
        self.end_headers()

        chunks = [
            {
                "choices": [{"delta": {"content": STREAM_CONTENT_A}, "role": "assistant"}],
                "usage": {"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
            },
            {"choices": [{"delta": {"content": STREAM_CONTENT_B}}]},
        ]
        for chunk in chunks:
            self.wfile.write(
                ("data: " + json.dumps(chunk, ensure_ascii=False) + "\n\n").encode("utf-8")
            )
            self.wfile.flush()
        self.wfile.write(b"data: [DONE]\n\n")
        self.wfile.flush()


def free_port() -> int:
    sock = socket.socket()
    sock.bind(("127.0.0.1", 0))
    port = sock.getsockname()[1]
    sock.close()
    return port


# -----------------------------------------------------------------------------
# 主流程
# -----------------------------------------------------------------------------
def main() -> int:
    parser = argparse.ArgumentParser(description="cgcode API E2E 冒烟测试")
    parser.add_argument("--binary", default="./cgcode-api", help="后端二进制路径")
    parser.add_argument("--port", type=int, default=39199, help="后端监听端口")
    parser.add_argument("--workdir", default=None, help="临时工作目录（默认自动创建）")
    parser.add_argument("--keep-workdir", action="store_true", help="测试结束后保留工作目录")
    args = parser.parse_args()

    binary_path = os.path.abspath(args.binary)
    if not os.path.exists(binary_path):
        print(f"[FATAL] 二进制不存在: {args.binary}")
        return 2

    cleanup_workdir = args.workdir is None
    workdir = os.path.abspath(args.workdir or tempfile.mkdtemp(prefix=".e2e-work-", dir=os.getcwd()))
    os.makedirs(workdir, exist_ok=True)
    log_dir = os.path.join(workdir, "logs")
    os.makedirs(log_dir, exist_ok=True)
    log_path = os.path.join(workdir, "backend.log")

    base_url = f"http://127.0.0.1:{args.port}"
    proc: subprocess.Popen | None = None
    mock_server: ThreadingHTTPServer | None = None
    mock_port = free_port()

    steps_passed = 0

    def step(index: int, label: str):
        print(f"[STEP {index}] {label} ...")

    try:
        # --- 启动假上游 -------------------------------------------------------
        mock_server = ThreadingHTTPServer(("127.0.0.1", mock_port), MockUpstream)
        threading.Thread(target=mock_server.serve_forever, daemon=True).start()
        print(f"[mock] 假上游监听 127.0.0.1:{mock_port}")

        # --- 启动后端 ---------------------------------------------------------
        env = os.environ.copy()
        env["SESSION_SECRET"] = secrets.token_hex(16)
        env["CRYPTO_SECRET"] = secrets.token_hex(16)
        env["CHANNEL_KEY_SECRET"] = secrets.token_hex(16)
        env["SQLITE_PATH"] = os.path.join(workdir, "e2e.db")
        env["TZ"] = "Asia/Shanghai"
        env["PORT"] = str(args.port)

        log_fh = open(log_path, "wb")
        proc = subprocess.Popen(
            [binary_path, "--port", str(args.port), "--log-dir", log_dir],
            cwd=workdir,
            env=env,
            stdout=log_fh,
            stderr=subprocess.STDOUT,
        )
        print(f"[backend] PID={proc.pid} 日志={log_path}")

        # --- STEP 1: 等待服务就绪 --------------------------------------------
        step(1, "等待 /api/status 就绪")
        ready = False
        for _ in range(60):
            try:
                status, data = ApiClient(base_url).get("/api/status")
                if status == 200 and data and data.get("success"):
                    ready = True
                    break
            except Exception:
                pass
            if proc.poll() is not None:
                raise RuntimeError("后端进程提前退出，见日志: " + log_path)
            time.sleep(1)
        assert_ok(ready, "后端 60 秒内未就绪")
        steps_passed += 1

        admin_client = ApiClient(base_url)

        # --- STEP 2: 初始化管理员 --------------------------------------------
        step(2, "系统初始化 + 管理员登录")
        status, data = admin_client.get("/api/setup")
        assert_ok(status == 200, f"GET /api/setup 状态异常: {status}")
        already_setup = bool(data and data.get("data", {}).get("status"))

        admin_password = random_password()
        if not already_setup:
            setup_body = {
                "username": ADMIN_USERNAME,
                "password": admin_password,
                "confirmPassword": admin_password,
                "SelfUseModeEnabled": False,
                "DemoSiteEnabled": False,
            }
            status, data = admin_client.post("/api/setup", setup_body)
            assert_ok(
                status == 200 and (not data or data.get("success", True)),
                f"POST /api/setup 失败: {status} {data}",
            )
            # 等待初始化完成
            for _ in range(30):
                status, data = admin_client.get("/api/status")
                if status == 200 and data and data.get("success"):
                    break
                time.sleep(1)

        status, data = admin_client.post(
            "/api/user/login",
            {"username": ADMIN_USERNAME, "password": admin_password},
        )
        assert_ok(status == 200 and data and data.get("success"), f"管理员登录失败: {status} {data}")
        login_data = data.get("data") or {}
        admin_client.access_token = login_data.get("access_token")
        admin_client.user_id = (login_data.get("user") or {}).get("id") or login_data.get("id") or 1
        assert_ok(admin_client.access_token, "管理员 access_token 为空")
        steps_passed += 1

        # --- STEP 3: 确认支付合规开关 ----------------------------------------
        step(3, "确认支付 / 卡密合规开关")
        status, data = admin_client.post("/api/option/payment_compliance", {"confirmed": True})
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"合规开关确认失败: {status} {data}")
        steps_passed += 1

        # --- STEP 4: 设置商业基础选项 ----------------------------------------
        step(4, "设置商业基础选项")
        options = {
            "SelfUseModeEnabled": "false",
            "RegisterEnabled": "true",
            "PasswordRegisterEnabled": "true",
            "EmailVerificationEnabled": "false",
            "TurnstileCheckEnabled": "false",
            "QuotaForNewUser": "0",
        }
        for key, value in options.items():
            status, data = admin_client.put("/api/option/", {"key": key, "value": value})
            assert_ok(status == 200 and (not data or data.get("success", True)),
                      f"选项 {key} 设置失败: {status} {data}")
        steps_passed += 1

        # --- STEP 5: 添加加密渠道（假上游） -----------------------------------
        step(5, "添加渠道（OpenAI 兼容，指向本地假上游）")
        channel_body = {
            "mode": "single",
            "channel": {
                "type": 1,  # constant.ChannelTypeOpenAI
                "name": "mock-upstream",
                "key": MOCK_UPSTREAM_KEY,
                "base_url": f"http://127.0.0.1:{mock_port}",
                "models": TEST_MODEL,
                "group": "default",
            },
        }
        status, data = admin_client.post("/api/channel/", channel_body)
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"添加渠道失败: {status} {data}")
        steps_passed += 1

        # --- STEP 6: 生成卡密 -------------------------------------------------
        step(6, "管理员生成 2 张测试卡密（每张 $1 额度）")
        status, data = admin_client.post(
            "/api/redemption/",
            {"name": "E2E测试包", "count": 2, "quota": UNIT_QUOTA, "expired_time": 0},
        )
        assert_ok(status == 200 and data and data.get("success"),
                  f"生成卡密失败: {status} {data}")
        keys = data.get("data") or []
        assert_ok(len(keys) == 2, f"应生成 2 张卡密，实际: {len(keys)}")
        steps_passed += 1

        # --- STEP 7: 新用户注册 / 零额度 / 兑换充值 / 防重放 ------------------
        step(7, "新用户注册、零额度校验、卡密兑换、防重放")
        user1 = ApiClient(base_url)
        u1_name = random_username("e2euser1")
        u1_pw = random_password()
        status, data = user1.post(
            "/api/user/register",
            {"username": u1_name, "password": u1_pw, "confirmPassword": u1_pw},
        )
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"注册用户1失败: {status} {data}")

        status, data = user1.post("/api/user/login", {"username": u1_name, "password": u1_pw})
        assert_ok(status == 200 and data and data.get("success"), f"用户1登录失败: {status} {data}")
        u1_login = data.get("data") or {}
        user1.access_token = u1_login.get("access_token")
        user1.user_id = (u1_login.get("user") or {}).get("id") or u1_login.get("id")
        assert_ok(user1.access_token, "用户1 access_token 为空")

        status, data = user1.get("/api/user/self")
        quota_before = (data.get("data") or {}).get("quota")
        assert_ok(quota_before == 0, f"新用户初始额度应为 0，实际: {quota_before}")

        status, data = user1.post("/api/user/topup", {"key": keys[0]})
        assert_ok(status == 200 and data and data.get("success"),
                  f"卡密兑换失败: {status} {data}")
        status, data = user1.get("/api/user/self")
        quota_after = (data.get("data") or {}).get("quota")
        assert_ok(quota_after == UNIT_QUOTA,
                  f"兑换后额度应为 {UNIT_QUOTA}，实际: {quota_after}")

        # 同一张卡密二次兑换必须失败（防重放）
        status, data = user1.post("/api/user/topup", {"key": keys[0]})
        replay_ok = bool(data and data.get("success"))
        assert_ok(not replay_ok, "同一张卡密重复兑换竟然成功（防重放失效）")
        status, data = user1.get("/api/user/self")
        quota_replay = (data.get("data") or {}).get("quota")
        assert_ok(quota_replay == UNIT_QUOTA, "重复兑换后额度不应变化")
        steps_passed += 1

        # --- STEP 8: 创建 API 令牌 -------------------------------------------
        step(8, "用户创建 API 令牌并取回完整 Key")
        status, data = user1.post(
            "/api/token/",
            {
                "name": "e2e-token",
                "remain_quota": 0,
                "expired_time": -1,
                "unlimited_quota": True,
                "model_limits_enabled": False,
            },
        )
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"创建令牌失败: {status} {data}")

        status, data = user1.get("/api/token/?p=0&size=100")
        tokens = ((data.get("data") or {}).get("items") or data.get("data") or [])
        if isinstance(tokens, dict):
            tokens = tokens.get("items") or []
        token_id = None
        for tok in tokens:
            if tok.get("name") == "e2e-token":
                token_id = tok.get("id")
                break
        assert_ok(token_id is not None, "未找到刚创建的令牌")

        status, data = user1.post(f"/api/token/{token_id}/key")
        assert_ok(status == 200 and data and data.get("success"), f"取回令牌 Key 失败: {status} {data}")
        token_key = (data.get("data") or {}).get("key")
        assert_ok(token_key, "令牌 Key 为空")
        steps_passed += 1

        # --- STEP 9: 非流式调用（扣费 + 渠道 Key 透传） -----------------------
        step(9, "非流式调用模型，校验响应内容、扣费与上游 Key 透传")
        hits_before = len(MockUpstream.hits)
        api_url = base_url + "/v1/chat/completions"
        headers = {
            "Authorization": "Bearer sk-" + token_key,
            "Content-Type": "application/json",
        }
        body = {"model": TEST_MODEL, "messages": [{"role": "user", "content": "ping"}]}
        req = urllib.request.Request(
            api_url, data=json.dumps(body).encode("utf-8"), headers=headers, method="POST"
        )
        try:
            resp = urllib.request.urlopen(req, timeout=20)
            http_status = resp.status
            raw = resp.read().decode("utf-8")
        except urllib.error.HTTPError as exc:
            http_status = exc.code
            raw = exc.read().decode("utf-8", errors="replace")
        assert_ok(http_status == 200, f"非流式调用 HTTP {http_status}: {raw}")
        assert_ok(MOCK_NONSTREAM_TEXT in raw, f"响应内容不含 {MOCK_NONSTREAM_TEXT}: {raw}")

        # 上游收到的渠道 Key 必须是解密后配置的渠道密钥
        assert_ok(
            len(MockUpstream.hits) > hits_before,
            "请求未到达假上游",
        )
        last_hit = MockUpstream.hits[-1]
        assert_ok(
            MOCK_UPSTREAM_KEY in last_hit["auth"],
            f"上游未收到正确渠道 Key，Authorization={last_hit['auth']!r}",
        )

        # 扣费可能在异步 goroutine 中落库，轮询直到额度/已用量反映扣费结果
        quota_after_call = UNIT_QUOTA
        used_after_call = 0
        for _ in range(10):
            status, data = user1.get("/api/user/self")
            self_data = data.get("data") or {}
            quota_after_call = self_data.get("quota", UNIT_QUOTA)
            used_after_call = self_data.get("used_quota", 0)
            if quota_after_call < UNIT_QUOTA or used_after_call > 0:
                break
            time.sleep(1)
        assert_ok(quota_after_call < UNIT_QUOTA,
                  f"调用后额度应被扣减，兑换后={UNIT_QUOTA} 调用后={quota_after_call}")
        assert_ok(used_after_call > 0, f"已用量应大于 0，实际={used_after_call}")
        steps_passed += 1

        # --- STEP 10: 流式调用（SSE） ----------------------------------------
        step(10, "流式调用模型，校验 SSE 逐字输出")
        body_stream = dict(body, stream=True)
        req = urllib.request.Request(
            api_url, data=json.dumps(body_stream).encode("utf-8"), headers=headers, method="POST"
        )
        resp = urllib.request.urlopen(req, timeout=20)
        stream_status = resp.status
        content_type = resp.headers.get("Content-Type", "")
        stream_raw = resp.read().decode("utf-8")
        resp.close()
        assert_ok(stream_status == 200, f"流式调用 HTTP {stream_status}")
        assert_ok("text/event-stream" in content_type, f"非 SSE 响应: {content_type}")
        assert_ok(STREAM_CONTENT_A in stream_raw and STREAM_CONTENT_B in stream_raw,
                  f"流式内容缺失: {stream_raw}")
        steps_passed += 1

        # --- STEP 11: 零额度用户调用必须被拦截 --------------------------------
        step(11, "零额度用户调用被拦截，请求不得到达上游")
        user2 = ApiClient(base_url)
        u2_name = random_username("e2euser2")
        u2_pw = random_password()
        status, data = user2.post(
            "/api/user/register",
            {"username": u2_name, "password": u2_pw, "confirmPassword": u2_pw},
        )
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"注册用户2失败: {status} {data}")
        status, data = user2.post("/api/user/login", {"username": u2_name, "password": u2_pw})
        assert_ok(status == 200 and data and data.get("success"), f"用户2登录失败: {status} {data}")
        u2_login = data.get("data") or {}
        user2.access_token = u2_login.get("access_token")
        user2.user_id = (u2_login.get("user") or {}).get("id") or u2_login.get("id")
        assert_ok(user2.access_token, "用户2 access_token 为空")

        status, data = user2.post(
            "/api/token/",
            {"name": "e2e-token-2", "remain_quota": 0, "expired_time": -1,
             "unlimited_quota": True, "model_limits_enabled": False},
        )
        assert_ok(status == 200 and (not data or data.get("success", True)),
                  f"用户2创建令牌失败: {status} {data}")
        status, data = user2.get("/api/token/?p=0&size=100")
        tokens2 = ((data.get("data") or {}).get("items") or data.get("data") or [])
        if isinstance(tokens2, dict):
            tokens2 = tokens2.get("items") or []
        token2_id = next((t.get("id") for t in tokens2 if t.get("name") == "e2e-token-2"), None)
        assert_ok(token2_id is not None, "用户2令牌未找到")
        status, data = user2.post(f"/api/token/{token2_id}/key")
        token2_key = (data.get("data") or {}).get("key")

        hits_before_block = len(MockUpstream.hits)
        headers2 = {
            "Authorization": "Bearer sk-" + token2_key,
            "Content-Type": "application/json",
        }
        req2 = urllib.request.Request(
            api_url, data=json.dumps(body).encode("utf-8"), headers=headers2, method="POST"
        )
        blocked_status = 0
        try:
            resp2 = urllib.request.urlopen(req2, timeout=20)
            blocked_status = resp2.status
            resp2.read()
        except urllib.error.HTTPError as exc:
            blocked_status = exc.code
        except urllib.error.URLError:
            blocked_status = -1
        assert_ok(
            blocked_status != 200,
            f"零额度用户调用竟然成功（HTTP {blocked_status}）",
        )
        assert_ok(
            len(MockUpstream.hits) == hits_before_block,
            "零额度请求被转发到了上游（不应发生）",
        )
        steps_passed += 1

        print("\nE2E SMOKE TEST PASSED")
        print(f"[info] 后端日志: {log_path}")
        print(f"[info] 工作目录: {workdir}")
        return 0

    except AssertionError as exc:
        print(f"\n[FAIL] 断言失败: {exc}")
        _dump_tail(log_path, 50)
        return 1
    except Exception as exc:  # noqa: BLE001
        print(f"\n[FAIL] 未预期错误: {exc}")
        _dump_tail(log_path, 50)
        return 1
    finally:
        if proc is not None and proc.poll() is None:
            proc.terminate()
            try:
                proc.wait(timeout=10)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait(timeout=10)
        if mock_server is not None:
            mock_server.shutdown()
        log_fh.close()
        if not args.keep_workdir and cleanup_workdir:
            shutil.rmtree(workdir, ignore_errors=True)


def _dump_tail(path: str, lines: int):
    try:
        with open(path, "r", encoding="utf-8", errors="replace") as fh:
            tail = fh.readlines()[-lines:]
        print("----- 后端日志尾部 -----")
        print("".join(tail))
    except OSError:
        pass


if __name__ == "__main__":
    sys.exit(main())

"""engine.agent 的工具授权回归：
默认只读档必须能自动调用只读连接器（如 kube_list），写工具仍需「需确认」。
"""
import asyncio
import json
import unittest
from types import SimpleNamespace
from unittest.mock import AsyncMock, patch

import engine
import hub


def tool(name, desc="d", schema=None):
    return SimpleNamespace(
        name=name,
        description=desc,
        inputSchema=schema or {"type": "object", "properties": {}},
    )


KUBE = tool("kube_list", "查看 K8s 资源")
KUBE_WRITE = tool("kube_update", "调整副本")
NOTIFY = tool("dingtalk_post", "发送群消息")


def run_agent(permission, chat_side_effect, invoke_side_effect=None, confirm=None, msgs=None):
    emitted = []
    tool_names_seen = []

    async def fake_chat(messages, model, tools, emit):
        tool_names_seen.append([t["function"]["name"] for t in tools])
        return await chat_side_effect(messages)

    async def fake_invoke(key, args):
        fake_invoke.calls.append((key, args))
        return invoke_side_effect(key, args) if invoke_side_effect else "[]"

    fake_invoke.calls = []

    async def fake_builtin():
        return {"kube_list": KUBE, "kube_update": KUBE_WRITE, "dingtalk_post": NOTIFY}

    confirm_calls = []

    async def fake_confirm(name, args):
        confirm_calls.append((name, args))
        return True

    with patch.object(engine, "chat", fake_chat), \
         patch.object(hub, "builtin", fake_builtin), \
         patch.object(hub, "invoke", fake_invoke):
        asyncio.run(
            engine.agent(
                msgs if msgs is not None else [], "m", [], permission,
                lambda k, v: emitted.append((k, v)),
                confirm or fake_confirm,
            )
        )
    return tool_names_seen, fake_invoke.calls, confirm_calls, emitted


class AgentPermissionTests(unittest.TestCase):
    def test_readonly_auto_invokes_readonly_kube_tool(self):
        async def chat(messages):
            # 第一轮：模型请求 kube_list；第二轮：基于工具结果收尾
            if any(m.get("role") == "tool" for m in messages):
                return "巡检结论：健康", []
            return "", [
                {"id": "c1", "type": "function",
                 "function": {"name": "kube_list", "arguments": json.dumps({"resource": "pods"})}}
            ]

        names, calls, confirms, _ = run_agent("只读", chat, lambda k, a: '[{"name":"p1"}]')
        self.assertIn("kube_list", names[0])
        self.assertNotIn("kube_update", names[0])
        self.assertNotIn("dingtalk_post", names[0])
        self.assertEqual(calls, [("kube_list", {"resource": "pods"})])
        self.assertEqual(confirms, [], "只读查询不应弹确认")

    def test_export_level_same_readonly_access(self):
        async def chat(messages):
            if any(m.get("role") == "tool" for m in messages):
                return "ok", []
            return "", [
                {"id": "c1", "type": "function",
                 "function": {"name": "kube_list", "arguments": "{}"}}
            ]

        names, calls, confirms, _ = run_agent("仅导出", chat)
        self.assertIn("kube_list", names[0])
        self.assertEqual(len(calls), 1)
        self.assertEqual(confirms, [])

    def test_write_tool_not_authorized_in_readonly(self):
        async def chat(messages):
            return "", [
                {"id": "c9", "type": "function",
                 "function": {"name": "kube_update",
                              "arguments": json.dumps({"deployment": "web"})}}
            ]

        with self.assertRaises(ValueError):
            run_agent("只读", chat)

    def test_full_access_still_requires_confirmation_for_write(self):
        async def chat(messages):
            if any(m.get("role") == "tool" for m in messages):
                return "done", []
            return "", [
                {"id": "c2", "type": "function",
                 "function": {"name": "kube_update",
                              "arguments": json.dumps({"deployment": "web", "action": "scale", "replicas": 2})}}
            ]

        confirmed = []

        async def confirm(name, args):
            confirmed.append((name, args))
            return True

        names, calls, confirms_calls, _ = run_agent("需确认", chat, confirm=confirm)
        self.assertIn("kube_update", names[0])
        self.assertEqual(len(confirmed), 1, "写操作必须逐次确认")
        self.assertEqual(len(calls), 1, "确认后才执行")

    def test_full_access_denied_by_user_does_not_invoke(self):
        async def chat(messages):
            if any(m.get("role") == "tool" for m in messages):
                return "已取消", []
            return "", [
                {"id": "c3", "type": "function",
                 "function": {"name": "dingtalk_post", "arguments": json.dumps({"text": "hi"})}}
            ]

        asked = []

        async def confirm(name, args):
            asked.append((name, args))
            return False

        names, calls, _, _ = run_agent("需确认", chat, confirm=confirm)
        self.assertEqual(len(asked), 1, "写操作仍应先请求确认")
        self.assertEqual(calls, [], "用户拒绝后不得调用")


    def test_weak_model_refusal_is_nudged_to_call_tool(self):
        calls = {"n": 0}

        async def chat(messages):
            calls["n"] += 1
            has_tool_result = any(m.get("role") == "tool" for m in messages)
            if has_tool_result:
                return "已根据真实数据完成巡检", []
            # 第一次：弱模型只回文字、不调工具（截图里的拒答行为）
            if calls["n"] == 1:
                return "当前是本地模式，我无法调用 kube_list。", []
            # 被纠正后第二次：发起工具调用
            return "", [
                {"id": "c9", "type": "function",
                 "function": {"name": "kube_list", "arguments": "{}"}}
            ]

        names, invokes, confirms, emitted = run_agent(
            "只读", chat,
            msgs=[{"role": "user", "content": "检查 Kubernetes 集群健康状况和异常副本"}],
        )
        self.assertEqual(len(invokes), 1, "纠正后必须真正执行一次只读工具")
        self.assertIn("kube_list", invokes[0])
        self.assertTrue(any("未发起工具调用" in str(v) for k, v in emitted if k == "step"))
        # 首轮拒答文本不应作为最终回答流出
        self.assertFalse(any("本地模式，我无法" in str(v) for k, v in emitted if k == "text"))


if __name__ == "__main__":
    unittest.main()

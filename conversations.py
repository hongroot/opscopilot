"""Project-scoped conversation management and copy-on-branch."""

import time
from fastapi import HTTPException
from pydantic import BaseModel, Field
from typing import Literal


class Action(BaseModel):
    op: Literal["rename", "pin", "archive", "branch"]
    name: str = Field(default="", max_length=100)
    end: int = Field(default=0, ge=0)


def install(app, get, put, create, running):
    @app.post("/api/conversations/{project}/{key}")
    async def change(project: str, key: str, x: Action):
        th = get(key, "thread")
        if th["project"] != project:
            raise HTTPException(404, "找不到任务")
        if key in running:
            raise HTTPException(409, "任务执行中，请稍后再试")
        if x.op == "branch":
            if x.end > len(th["messages"]):
                raise HTTPException(400, "无效的消息位置")
            return create(
                "thread",
                name="分支 · " + th["name"][:80],
                project=project,
                messages=th["messages"][: x.end],
                parent=key,
                updated=time.time(),
            )
        if x.op == "rename":
            if not x.name.strip():
                raise HTTPException(400, "请填写名称")
            th["name"] = x.name.strip()
        if x.op == "archive":
            th["archived"] = not th.get("archived")
        if x.op == "pin":
            th["pinned"] = not th.get("pinned")
        return put(th)

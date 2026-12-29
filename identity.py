"""One workspace owner, salted scrypt password and opaque server sessions."""
import asyncio, hashlib, hmac, secrets, time
from collections import deque
from fastapi import Request, Response, HTTPException
from pydantic import BaseModel, Field


class Credentials(BaseModel):
    account: str = Field(min_length=2, max_length=100)
    password: str = Field(min_length=10, max_length=256)
    remember: bool = False


def derive(password, salt):
    return hashlib.scrypt(password.encode(), salt=salt, n=32768, r=8, p=1, maxmem=67108864)


def install(app, db):
    db.execute("CREATE TABLE IF NOT EXISTS owner(id INTEGER PRIMARY KEY CHECK(id=1), account TEXT, salt BLOB, digest BLOB)")
    db.execute("CREATE TABLE IF NOT EXISTS sessions(digest TEXT PRIMARY KEY, expiry INTEGER)")
    db.execute("CREATE TABLE IF NOT EXISTS duty_users(account TEXT PRIMARY KEY,salt BLOB,digest BLOB)")
    if "member" not in [r[1] for r in db.execute("PRAGMA table_info(sessions)")]:
        db.execute("ALTER TABLE sessions ADD COLUMN member TEXT")
    attempts = deque()
    cookie = "ops_session"

    def owner():
        return db.execute("SELECT account,salt,digest FROM owner WHERE id=1").fetchone()

    def fingerprint(req):
        return hashlib.sha256(req.cookies.get(cookie,"").encode()).hexdigest()

    def user(req):
        row=db.execute("SELECT member FROM sessions WHERE digest=? AND expiry>?",(fingerprint(req),time.time())).fetchone()
        return (row[0] or owner()[0]) if row else None

    import team
    team.install(app,db,user)

    @app.get("/api/members")
    async def members():
        return [r[0] for r in db.execute("SELECT account FROM duty_users ORDER BY account")]

    @app.post("/api/members")
    async def add(data:Credentials):
        name=data.account.strip()
        if len(name)<2 or name==owner()[0] or len(data.password.strip())<10:raise HTTPException(400,"请检查账号和密码")
        salt=secrets.token_bytes(16)
        digest=await asyncio.to_thread(derive,data.password,salt)
        if not db.execute("INSERT OR IGNORE INTO duty_users VALUES(?,?,?)",(name,salt,digest)).rowcount:raise HTTPException(409,"账号已存在")
        return {"ok":True}

    @app.post("/api/revoke")
    async def revoke(data:dict):
        name=data.get("account")
        db.execute("UPDATE duty SET handler='' WHERE handler=? AND closed=0",(name,))
        db.execute("DELETE FROM duty_users WHERE account=?",(name,))
        db.execute("DELETE FROM sessions WHERE member=?",(name,))
        return {"ok":True}

    @app.get("/api/session")
    async def status(req:Request, response:Response):
        response.headers["Cache-Control"]="no-store"
        row=owner()
        return {"setup":not row,"account":user(req),"member":bool(row and user(req) and user(req)!=row[0])}

    @app.post("/api/session/{action}")
    async def login(action:str, req:Request, response:Response, data:Credentials):
        row=owner()
        name=data.account.strip()
        if len(name)<2 or len(data.password.strip())<10:
            raise HTTPException(400,"账号至少 2 个字符，密码至少 10 个字符")
        if action=="setup" and row:
            raise HTTPException(409,"已设置管理员，请刷新后登录")
        if action not in ("login","setup") or (action=="login" and not row):
            raise HTTPException(400,"请刷新页面后重试")
        now=time.time()
        while attempts and attempts[0]<now-60:
            attempts.popleft()
        if len(attempts)>=8:
            raise HTTPException(429,"尝试次数过多，请一分钟后再试")
        attempts.append(now)
        member=bool(row and row[0]!=name)
        if member:
            row=db.execute("SELECT account,salt,digest FROM duty_users WHERE account=?",(name,)).fetchone() or row
        salt=row[1] if row else secrets.token_bytes(16)
        digest=await asyncio.to_thread(derive,data.password,salt)
        if not row:
            if not db.execute("INSERT OR IGNORE INTO owner VALUES (1,?,?,?)",(name,salt,digest)).rowcount:
                raise HTTPException(409,"管理员已创建，请刷新后登录")
        elif not hmac.compare_digest(row[2],digest) or name!=row[0]:
            raise HTTPException(401,"账号或密码不正确")
        if member and not db.execute("SELECT 1 FROM duty_users WHERE account=? AND digest=?",(name,digest)).fetchone():
            raise HTTPException(401,"账号已停用")
        attempts.clear()
        token=secrets.token_urlsafe(32)
        ttl=86400*(14 if data.remember else 1)
        db.execute("DELETE FROM sessions WHERE expiry<=? OR digest=?",(now,fingerprint(req)))
        db.execute("INSERT INTO sessions VALUES (?,?,?)",(hashlib.sha256(token.encode()).hexdigest(),int(now)+ttl,name if member else None))
        secure=req.url.scheme=="https" or req.headers.get("origin","").startswith("https://")
        response.set_cookie(cookie,token,max_age=ttl if data.remember else None,httponly=True,secure=secure,samesite="lax")
        return {"account":name,"member":member}

    @app.delete("/api/session")
    async def logout(req:Request,response:Response):
        db.execute("DELETE FROM sessions WHERE digest=?",(fingerprint(req),))
        response.delete_cookie(cookie)
        return {"ok":True}

    def valid(req):
        name=user(req)
        if name and name!=owner()[0]:
            import re
            if not re.fullmatch(r"/api/duty(?:/[0-9]+)?",req.url.path):return False
        return bool(name)
    return valid

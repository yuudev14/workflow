from dataclasses import dataclass
from typing import Annotated

from fastapi import Depends, Header, Request

from core.exceptions.errors import Unauthorized


@dataclass
class CurrentUser:
    id: str
    token: str


def bearer(authorization: Annotated[str | None, Header()] = None) -> str:
    scheme, _, token = (authorization or "").partition(" ")
    if scheme.lower() != "bearer" or not token.strip():
        raise Unauthorized()
    return token.strip()


async def current_user(request: Request, token: Annotated[str, Depends(bearer)]) -> CurrentUser:
    user_id = await request.app.state.services.ytsoar.whoami(token)
    return CurrentUser(id=user_id, token=token)

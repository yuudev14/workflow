from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse

from core.exceptions.errors import AppError


def register_error_handlers(app: FastAPI) -> None:
    @app.exception_handler(AppError)
    async def handle_app_error(request: Request, err: AppError) -> JSONResponse:
        return JSONResponse({"detail": err.detail}, status_code=err.status)

class AppError(Exception):
    """An error with an HTTP status. The handler in handlers.py turns it into the response."""

    status = 500
    detail = "internal server error"

    def __init__(self, detail: str | None = None):
        self.detail = detail or self.detail
        super().__init__(self.detail)


class Unauthorized(AppError):
    status = 401
    detail = "unauthorized"


class NotFound(AppError):
    status = 404
    detail = "not found"


class YTSoarUnavailable(AppError):
    status = 502
    detail = "could not reach YTSoar"

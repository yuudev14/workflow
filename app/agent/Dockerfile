FROM python:3.13-slim
COPY --from=ghcr.io/astral-sh/uv:0.11.32 /uv /bin/uv

WORKDIR /app
# the virtual environment is outside /app, so the dev volume on /app cannot hide it
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PROJECT_ENVIRONMENT=/opt/venv PATH="/opt/venv/bin:$PATH"
COPY pyproject.toml uv.lock ./
RUN uv sync --frozen --no-dev
COPY . .

RUN useradd --system --uid 10001 agent
USER agent
EXPOSE 8000
CMD ["uvicorn", "--factory", "main:main", "--host", "0.0.0.0", "--port", "8000"]

from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    # provider:model, for example openai:gpt-4.1. The provider key comes from its own variable
    # (OPENAI_API_KEY, ANTHROPIC_API_KEY and so on). See .env.sample.
    agent_model: str = "anthropic:claude-sonnet-5-5"
    ytsoar_api_url: str = "http://ytsoar_api:8080"
    agent_database_url: str

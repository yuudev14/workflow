from pydantic_settings import BaseSettings


class Settings(BaseSettings):
    # provider:model, for example anthropic:claude-sonnet-5-5. The provider key comes from its
    # own variable (ANTHROPIC_API_KEY and so on).
    agent_model: str
    ytsoar_api_url: str = "http://ytsoar_api:8080"
    agent_database_url: str

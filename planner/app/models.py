from __future__ import annotations

from pydantic import BaseModel, ConfigDict, Field, field_validator


class PlanRequest(BaseModel):
    model_config = ConfigDict(extra="forbid")

    topics: list[str] = Field(min_length=1, max_length=8)
    essentials_per_topic: int = Field(default=5, ge=1, le=8)

    @field_validator("topics")
    @classmethod
    def clean_topics(cls, topics: list[str]) -> list[str]:
        cleaned = [" ".join(topic.split()) for topic in topics]
        if any(not topic or len(topic) > 120 for topic in cleaned):
            raise ValueError("topics must contain 1 to 120 visible characters")
        if len({topic.casefold() for topic in cleaned}) != len(cleaned):
            raise ValueError("topics must be unique")
        return cleaned


class EssentialItem(BaseModel):
    model_config = ConfigDict(extra="forbid")

    name: str = Field(min_length=1, max_length=100)
    search_query: str = Field(min_length=1, max_length=160)
    reason: str = Field(min_length=1, max_length=240)
    priority: int = Field(ge=1, le=5)


class TopicPlan(BaseModel):
    model_config = ConfigDict(extra="forbid")

    topic: str = Field(min_length=1, max_length=120)
    essentials: list[EssentialItem] = Field(min_length=1, max_length=8)


class PlanResponse(BaseModel):
    model_config = ConfigDict(extra="forbid")

    plans: list[TopicPlan] = Field(min_length=1, max_length=8)
    model: str


class ModelPayload(BaseModel):
    model_config = ConfigDict(extra="forbid")

    plans: list[TopicPlan] = Field(min_length=1, max_length=8)


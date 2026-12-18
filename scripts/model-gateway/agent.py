"""Synthetic managed agent for the local model gateway qualification."""

import json
import os
import uuid

import httpx
from agents import Agent, ModelSettings, OpenAIChatCompletionsModel
from openai import AsyncOpenAI
from openai_agents_adapter import OpenAIAgentsRunContext


def build(context: OpenAIAgentsRunContext, alias: str, include_usage: bool | None = True) -> Agent:
    # Keep the run ID local. Use a random correlation ID for each model request.
    def record(kind: str, **details) -> None:
        with open(os.environ["RUNKITE_OPENAI_E2E_COUNTERS"], "a", encoding="utf-8") as log:
            print(json.dumps({"kind": kind, "run_id": context.run_id, "alias": alias, **details}), file=log)

    async def sending(request: httpx.Request) -> None:
        call = uuid.uuid4().hex
        request.headers["x-litellm-call-id"] = call
        body = json.loads(request.content)
        record("sent", call=call, options=body.get("stream_options"), requested=body["model"])

    async def received(response: httpx.Response) -> None:
        record("received", status=response.status_code, call=response.headers.get("x-litellm-call-id"))

    client = AsyncOpenAI(
        base_url=f"http://127.0.0.1:{int(os.environ['PILOT_PORT'])}/v1",
        api_key=os.environ["PILOT_KEY"],
        max_retries=0,
        timeout=20,
        http_client=httpx.AsyncClient(trust_env=False, event_hooks={"request": [sending], "response": [received]}),
    )
    return Agent(
        name="Local pilot",
        model_settings=ModelSettings(include_usage=include_usage),
        model=OpenAIChatCompletionsModel(model=alias, openai_client=client),
    )


def agent(context: OpenAIAgentsRunContext) -> Agent:
    return build(context, "pilot-priced")


def unpriced(context: OpenAIAgentsRunContext) -> Agent:
    return build(context, "pilot-unpriced")


def sdk_defaults(context: OpenAIAgentsRunContext) -> Agent:
    return build(context, "pilot-priced", None)


def unknown(context: OpenAIAgentsRunContext) -> Agent:
    return build(context, "pilot-missing")


# The shared harness also registers this factory.
slow_agent = agent

"""Sinh các TypeScript interfaces từ hợp đồng OpenAPI của TN Assistant."""

from __future__ import annotations

import argparse
import json
from pathlib import Path
from typing import Any


def schema_type(schema: dict[str, Any]) -> str:
    """Chuyển một schema OpenAPI thành kiểu TypeScript ổn định và bảo thủ."""
    if "$ref" in schema:
        return schema["$ref"].rsplit("/", 1)[-1]
    if "oneOf" in schema:
        return " | ".join(schema_type(item) for item in schema["oneOf"])
    if "allOf" in schema:
        return " & ".join(schema_type(item) for item in schema["allOf"])

    kind = schema.get("type")
    if kind == "array":
        return f"Array<{schema_type(schema.get('items', {}))}>"
    if kind == "object":
        additional = schema.get("additionalProperties")
        if isinstance(additional, dict):
            return f"Record<string, {schema_type(additional)}>"
        if additional is True or not schema.get("properties"):
            return "Record<string, unknown>"
        # Inline object payloads are intentionally open at the client boundary.
        return "Record<string, unknown>"
    if kind in {"integer", "number"}:
        return "number"
    if kind == "boolean":
        return "boolean"
    if kind == "string":
        return "string"
    return "unknown"


def render_schema(name: str, schema: dict[str, Any]) -> list[str]:
    if schema.get("type") != "object" or not schema.get("properties"):
        return [f"export type {name} = {schema_type(schema)};", ""]

    required = set(schema.get("required", []))
    lines = [f"export interface {name} {{"]
    for field, value in schema["properties"].items():
        optional = "" if field in required else "?"
        value_type = schema_type(value)
        if value.get("nullable"):
            value_type += " | null"
        lines.append(f'  "{field}"{optional}: {value_type};')
    lines.extend(["}", ""])
    return lines


def main() -> None:
    parser = argparse.ArgumentParser(description="Generate Admin TypeScript DTOs from OpenAPI")
    parser.add_argument(
        "--input",
        type=Path,
        default=Path(__file__).resolve().parent.parent / "api" / "openapi.json",
    )
    parser.add_argument(
        "--output",
        type=Path,
        default=Path(__file__).resolve().parent.parent / "admin" / "src" / "generated" / "api.ts",
    )
    args = parser.parse_args()
    spec = json.loads(args.input.read_text(encoding="utf-8"))
    schemas = spec["components"]["schemas"]
    lines = [
        "// Generated from api/openapi.json. Edit backend/generate_openapi.py, then regenerate.",
        "",
    ]
    for name, schema in schemas.items():
        lines.extend(render_schema(name, schema))
    args.output.parent.mkdir(parents=True, exist_ok=True)
    args.output.write_text("\n".join(lines), encoding="utf-8", newline="\n")
    print(f"TypeScript DTOs: {len(schemas)} schemas -> {args.output}")


if __name__ == "__main__":
    main()

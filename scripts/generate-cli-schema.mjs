// Extract persisted CLI types with the same TypeScript installation as the source checkout.
// Usage: node scripts/generate-cli-schema.mjs /path/to/code-cli > internal/cliconfig/config.schema.json
import { createRequire } from "node:module";
import path from "node:path";
import { execFileSync } from "node:child_process";

const cli = path.resolve(process.argv[2]);
const revision = "40834c52e693471ff2db2304472fafa19c6598c7";
const ts = createRequire(path.join(cli, "package.json"))("typescript");
const config = ts.readConfigFile(
  path.join(cli, "tsconfig.json"),
  ts.sys.readFile,
);
const settings = ts.parseJsonConfigFileContent(config.config, ts.sys, cli);
const sourcePath = path.join(cli, "src/types.ts");
const projectPath = path.join(
  cli,
  "src/permissions/localProjectPermissions.ts",
);
const program = ts.createProgram([sourcePath, projectPath], settings.options);
const checker = program.getTypeChecker();
const source = program.getSourceFile(sourcePath);
const contract = source.statements.find(
  (node) =>
    ts.isInterfaceDeclaration(node) && node.name.text === "AutohandConfig",
);
const definitions = {};
const files = new Set([
  "src/config.ts",
  "src/runConfigOverlay.ts",
  "src/core/agent/StatusBarConfig.ts",
]);
const sorted = (entries) =>
  entries.sort(([a], [b]) => (a < b ? -1 : a > b ? 1 : 0));
function schema(type) {
  const f = type.flags;
  if (f & ts.TypeFlags.Any)
    throw Error("Unexpected any in CLI type " + checker.typeToString(type));
  if (f & ts.TypeFlags.Unknown) return {};
  if (f & ts.TypeFlags.StringLiteral || f & ts.TypeFlags.NumberLiteral)
    return { const: type.value };
  if (f & ts.TypeFlags.BooleanLiteral)
    return { const: type.intrinsicName === "true" };
  if (f & ts.TypeFlags.TemplateLiteral) {
    if (type.types.some((t) => !(t.flags & ts.TypeFlags.String)))
      throw Error("Unsupported template: " + checker.typeToString(type));
    return { type: "string", pattern: "^" + type.texts.join(".*") + "$" };
  }
  for (const [flag, name] of [
    [ts.TypeFlags.String, "string"],
    [ts.TypeFlags.Number, "number"],
    [ts.TypeFlags.Boolean, "boolean"],
    [ts.TypeFlags.Null, "null"],
  ]) {
    if (f & flag) return { type: name };
  }
  if (type.isUnion()) {
    const items = type.types
      .filter((t) => !(t.flags & ts.TypeFlags.Undefined))
      .map(schema);
    if (items.length === 1) return items[0];
    if (items.every((item) => Object.hasOwn(item, "const"))) {
      const values = items.map((item) => item.const);
      if (
        values.length === 2 &&
        values.includes(true) &&
        values.includes(false)
      )
        return { type: "boolean" };
      return { enum: values };
    }
    return { anyOf: items };
  }
  if (checker.isArrayType(type))
    return { type: "array", items: schema(checker.getTypeArguments(type)[0]) };
  if (!(f & ts.TypeFlags.Object))
    throw Error("Unexpected CLI type " + checker.typeToString(type));
  const symbol = type.getSymbol();
  const declaration = symbol?.declarations?.find(ts.isInterfaceDeclaration);
  const localPermissionType = declaration
    ?.getSourceFile()
    .fileName.endsWith("/src/permissions/types.ts");
  const name = declaration
    ? (localPermissionType ? "Project" : "") + symbol.name
    : undefined;
  if (name) {
    files.add(path.relative(cli, declaration.getSourceFile().fileName));
    if (!Object.hasOwn(definitions, name)) {
      definitions[name] = {};
      definitions[name] = object(type);
    }
    return { $ref: "#/definitions/" + name };
  }
  return object(type);
}
function object(type) {
  const shape = { type: "object", additionalProperties: false };
  const properties = {};
  const required = [];
  for (const field of checker.getPropertiesOfType(type)) {
    const loc = field.valueDeclaration || field.declarations?.[0] || contract;
    properties[field.name] = schema(
      checker.getTypeOfSymbolAtLocation(field, loc),
    );
    if (field.declarations?.[0])
      files.add(
        path.relative(cli, field.declarations[0].getSourceFile().fileName),
      );
    if (!(field.flags & ts.SymbolFlags.Optional)) required.push(field.name);
  }
  if (Object.keys(properties).length)
    shape.properties = Object.fromEntries(sorted(Object.entries(properties)));
  if (required.length) shape.required = required.sort();
  for (const info of checker.getIndexInfosOfType(type)) {
    if (info.keyType.flags & ts.TypeFlags.String)
      shape.additionalProperties = schema(info.type);
    else if (info.keyType.flags & ts.TypeFlags.TemplateLiteral) {
      shape.patternProperties = {
        [schema(info.keyType).pattern]: schema(info.type),
      };
    } else
      throw Error(
        "Unexpected dictionary key " + checker.typeToString(info.keyType),
      );
  }
  return shape;
}
const root = schema(checker.getTypeAtLocation(contract));
const project = program
  .getSourceFile(projectPath)
  .statements.find(
    (node) =>
      ts.isInterfaceDeclaration(node) &&
      node.name.text === "LocalProjectSettings",
  );
schema(checker.getTypeAtLocation(project));
const globalProps = definitions.AutohandConfig.properties;
definitions.WorkspaceConfig = {
  type: "object",
  additionalProperties: false,
  properties: { hooks: globalProps.hooks, mcp: globalProps.mcp },
};
delete definitions.ProjectPermissionSettings.properties.workspaceScopes;
// AgentDependencyComposer supplies the user's settings directly to PermissionManager,
// which reads its richer PermissionSettings (including tool-pattern policies).
Object.assign(
  definitions.PermissionSettings.properties,
  definitions.ProjectPermissionSettings.properties,
);
files.add("src/core/agent/AgentDependencyComposer.ts");
files.add("src/permissions/localProjectPermissions.ts");
files.add("src/core/legacyHookEvents.ts");
// src/config.ts strips the workspace trust decision; it belongs to the runtime.
delete definitions.PermissionSettings.properties.workspaceScopes;
// The loader accepts partial provider sections; their missing defaults are resolved at runtime.
for (const [name, spec] of Object.entries(definitions)) {
  if (
    spec.properties?.model &&
    ![
      "BlueprintLocalSettings",
      "CustomProviderSettings",
      "ExtensionProviderSettings",
    ].includes(name)
  ) {
    delete spec.required;
  }
}
// ConfigProfile overlays are leaf patches. Validate the profile after merging it over the base in Go.
// The CLI loads and uses pluginDir when constructing its tools registry, even
// though this field is declared in BareLoadedConfig rather than AutohandConfig.
globalProps.pluginDir = { type: "string" };
files.add("src/extensions/cli.ts");
const profileKeys = Object.keys(globalProps).filter(
  (key) => !["profiles", "auth"].includes(key),
);
globalProps.profiles = {
  type: "object",
  additionalProperties: {
    type: "object",
    propertyNames: { enum: profileKeys },
  },
};
const properties = (name) => definitions[name].properties;
properties("AgentSettings").subagentMaxIterations = {
  type: "integer",
  minimum: 1,
  maximum: 1000,
};
properties(
  "FeatureFlagSettings",
).multi_agent_v2.properties.max_concurrent_threads_per_session = {
  type: "integer",
  minimum: 1,
  maximum: 64,
};
properties("AutohandConfig").tools.properties.maxCommandOutputChars = {
  type: "integer",
  minimum: 1024,
};
properties("BlueprintLocalSettings").modelSha256.pattern = "^[a-f0-9]{64}$";
for (const field of ["model", "modelPath"])
  properties("BlueprintLocalSettings")[field].pattern = "\\S";
properties("TracesSettings").pollIntervalMs = {
  type: "integer",
  minimum: 1000,
  maximum: 3600000,
};
properties("TracesSettings").consentVersion = { type: "integer", minimum: 1 };
definitions.ShellSettings.dependencies = { dialect: ["executable"] };
properties("ShellSettings").executable.pattern = "\\S";
for (const key of ["include", "exclude"])
  properties("ShellSettings").env.properties[key].items.pattern = "\\S";
const mcp = definitions.McpServerConfigEntry;
for (const key of ["name", "managedConnectorId"])
  mcp.properties[key].pattern = "\\S";
mcp.properties.managedConnectorRevision = { type: "integer", minimum: 0 };
mcp.allOf = [
  {
    if: { properties: { transport: { const: "stdio" } } },
    then: {
      required: ["command"],
      properties: { command: { pattern: "\\S" } },
    },
    else: { required: ["url"], properties: { url: { pattern: "\\S" } } },
  },
];
for (const field of ["displayName", "baseUrl", "model"])
  properties("CustomProviderSettings")[field].pattern = "\\S";
properties("CustomProviderSettings").contextWindow.exclusiveMinimum = 0;
definitions.CustomProviderSettings.required.push("baseUrl");
definitions.StatusSectionConfig.required = ["id"];
const eventProp = definitions.HookDefinition.properties.event;
const legacyHook = structuredClone(definitions.HookDefinition);
delete legacyHook.properties.event;
legacyHook.required = ["command"];
definitions.LegacyHook = legacyHook;
const hookEventNames = eventProp.enum;
if (!Array.isArray(hookEventNames)) throw Error("Hook event type changed");
definitions.HooksSettings.patternProperties = {
  ["^(?:" + hookEventNames.join("|") + ")$"]: {
    anyOf: [
      { type: "string" },
      {
        type: "array",
        items: {
          anyOf: [{ type: "string" }, { $ref: "#/definitions/LegacyHook" }],
        },
      },
    ],
  },
};
properties("ExtensionProviderSettings").model.pattern = "\\S";
const sectionIDs = source.statements
  .filter(ts.isVariableStatement)
  .flatMap((s) => s.declarationList.declarations)
  .find((d) => d.name.getText() === "STATUS_SECTION_IDS");
properties("StatusSectionConfig").id = {
  enum: sectionIDs.initializer.expression.elements.map((node) => node.text),
};
// The CLI permits its historical Vertex provider alias and migrates the former flat OpenRouter file.
for (const name of ["AutohandConfig", "LocalProjectSettings"]) {
  const alternatives = properties(name).provider.anyOf;
  for (const form of alternatives) {
    if (form.pattern?.startsWith("^extension:"))
      form.pattern = "^extension:[a-z][a-z0-9-]*(?:[.-][a-z0-9-]+)*$";
    if (form.pattern?.startsWith("^custom:")) form.pattern = "^custom:.+$";
  }
  alternatives.push({ const: "vertex" });
}
const legacy = {
  type: "object",
  required: ["api_key"],
  additionalProperties: false,
  properties: {
    ...globalProps,
    api_key: { type: "string" },
    base_url: { type: "string" },
    model: { type: "string" },
    max_tokens: { type: "number" },
    dry_run: { type: "boolean" },
    log_level: { type: "string" },
  },
};
for (const file of files) {
  if (file.startsWith("src/"))
    execFileSync("git", ["-C", cli, "diff", "--quiet", revision, "--", file]);
}
console.log(
  JSON.stringify(
    {
      $schema: "http://json-schema.org/draft-07/schema#",
      title: "Autohand Code CLI configuration",
      description:
        "Persisted user configuration for autohandai/code-cli at " + revision,
      anyOf: [root, legacy],
      definitions: Object.fromEntries(sorted(Object.entries(definitions))),
    },
    null,
    2,
  ),
);

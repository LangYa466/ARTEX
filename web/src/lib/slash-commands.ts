export interface SlashCommand {
  name: string;
  description: string;
  hint?: string;
  takesArgs?: boolean;
}

export const mainChatSlashCommands = [
  {
    name: "compact",
    description: "压缩当前会话并开启新会话",
    hint: "总结成摘要，原会话仍可切回",
  },
  {
    name: "fork",
    description: "Fork 当前会话为分支会话",
    hint: "复制模型上下文，原会话保留",
  },
  {
    name: "btw",
    description: "旁路提问，不打断主 Agent",
    hint: "运行中也可用，例如 /btw 这句话什么意思",
    takesArgs: true,
  },
] satisfies readonly SlashCommand[];

export function activeSlash(value: string, caret: number) {
  const before = value.slice(0, caret);
  if (!before.startsWith("/")) return null;
  const query = before.slice(1);
  if (/\s/.test(query) || query.length > 40) return null;
  const rest = value.slice(caret);
  const whitespace = rest.search(/\s/);
  const end = whitespace < 0 ? value.length : caret + whitespace;
  return { start: 0, end, query };
}

export function slashCommandMatches(query: string, commands: readonly SlashCommand[]) {
  const needle = query.trim().toLowerCase();
  return commands.filter((command) => command.name.toLowerCase().startsWith(needle));
}

export function parseSlashCommand(text: string) {
  const match = /^\/([a-z][\w-]*)(?:\s+([\s\S]*))?$/i.exec(text.trim());
  if (!match) return null;
  return { name: match[1].toLowerCase(), args: (match[2] ?? "").trim() };
}

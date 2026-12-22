const MIN_CHARACTERS = 8;
const MAX_BYTES = 72;

export const passwordHint = `至少 ${MIN_CHARACTERS} 个字符，不超过 ${MAX_BYTES} 个 UTF-8 字节`;

// Match validatePassword in server/auth.go without truncating or normalizing input.
export function newPasswordError(password: string): string {
  if (password.length <= MAX_BYTES) {
    let count = 0;
    for (const _ of password) {
      if (++count === MIN_CHARACTERS) break;
    }
    if (count < MIN_CHARACTERS) return `密码长度至少 ${MIN_CHARACTERS} 个字符`;
    if (new TextEncoder().encode(password).length <= MAX_BYTES) return "";
  }
  return `密码长度不能超过 ${MAX_BYTES} 个 UTF-8 字节`;
}

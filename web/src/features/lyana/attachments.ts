// features/lyana/attachments.ts — the browser-side half of the chat attachment contract.
//
// The server has its own limits (internal/web/hermes_http.go: 4 files, 6 MiB each, 16 MiB together, images and plain
// text only). Reading a 200 MB video into a base64 string before finding out the server refuses it is how a phone tab
// gets killed, so the same checks run here before FileReader is ever constructed.
import type { ChatAttachment } from "./useLyanaChat";

export const MAX_ATTACHMENTS = 4;
export const MAX_ATTACHMENT_BYTES = 6 << 20;
export const MAX_ATTACHMENT_TOTAL = 16 << 20;

const PLAIN_TEXT_NAME = /\.(txt|md|markdown|csv|json|yaml|yml|log|toml|ini)$/i;

function mediaTypeOf(file: File): string {
  return (file.type || "application/octet-stream").toLowerCase();
}

function typeAllowed(file: File): boolean {
  const mediaType = mediaTypeOf(file);
  return (
    mediaType.startsWith("image/") ||
    mediaType.startsWith("text/") ||
    mediaType === "application/json" ||
    mediaType === "application/xml" ||
    PLAIN_TEXT_NAME.test(file.name)
  );
}

/** The decoded byte length of a base64 string without a `data:` prefix. */
function decodedBytes(data: string): number {
  const padding = data.endsWith("==") ? 2 : data.endsWith("=") ? 1 : 0;
  return Math.max(0, Math.floor((data.length * 3) / 4) - padding);
}

function attachmentProblem(file: File): string | undefined {
  if (file.size > MAX_ATTACHMENT_BYTES) return `"${file.name}" is larger than 6 MB.`;
  if (!typeAllowed(file)) {
    return `"${file.name}" is a ${mediaTypeOf(file)} file — only images and plain text can be sent today.`;
  }
  return undefined;
}

function readFile(file: File): Promise<ChatAttachment> {
  return new Promise<ChatAttachment>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      const result = String(reader.result ?? "");
      resolve({
        name: file.name,
        media_type: file.type || "application/octet-stream",
        data: result.slice(result.indexOf(",") + 1),
      });
    };
    reader.onerror = () => reject(new Error(`Could not read ${file.name}`));
    reader.readAsDataURL(file);
  });
}

/** Checks every chosen file against the server's limits, reads only the ones that fit, and returns the reasons for
 *  the rest so the screen can show them. */
export async function readAttachments(
  files: File[],
  pending: ChatAttachment[] = [],
): Promise<{ attachments: ChatAttachment[]; problems: string[] }> {
  const problems: string[] = [];
  let count = pending.length;
  let total = pending.reduce((sum, attachment) => sum + decodedBytes(attachment.data), 0);
  const accepted: File[] = [];
  let tooMany = false;
  for (const file of files) {
    if (count >= MAX_ATTACHMENTS) {
      tooMany = true;
      continue;
    }
    const problem = attachmentProblem(file);
    if (problem !== undefined) {
      problems.push(problem);
      continue;
    }
    if (total + file.size > MAX_ATTACHMENT_TOTAL) {
      problems.push(`Those files are larger than 16 MB together.`);
      continue;
    }
    count += 1;
    total += file.size;
    accepted.push(file);
  }
  if (tooMany) problems.push(`Send at most ${MAX_ATTACHMENTS} files at once.`);
  const attachments = await Promise.all(accepted.map(readFile));
  return { attachments, problems };
}

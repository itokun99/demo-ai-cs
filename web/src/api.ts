import ky from "ky";
import * as z from "zod/mini";

const replySchema = z.object({
  kind: z.enum(["answer", "handoff"]),
  text: z.string().check(z.minLength(1)),
});

const contactsSchema = z.object({
  whatsapp: z.optional(z.string().check(z.regex(/^https:\/\/wa\.me\/[1-9]\d{6,14}$/))),
  telegram: z.optional(z.string().check(z.regex(/^https:\/\/t\.me\/[A-Za-z][A-Za-z0-9_]{4,31}$/))),
});

export type Reply = Readonly<z.infer<typeof replySchema>>;
export type Contacts = Readonly<z.infer<typeof contactsSchema>>;

export async function sendQuestion(message: string, signal: AbortSignal): Promise<Reply> {
  const value = await ky.post("/api/widget/chat", {
    json: { message },
    timeout: 30_000,
    retry: 0,
    signal,
  }).json();
  return replySchema.parse(value);
}

export async function getContacts(signal: AbortSignal): Promise<Contacts> {
  const value = await ky.get("/api/widget/contacts", { timeout: 5_000, retry: 0, signal }).json();
  return contactsSchema.parse(value);
}

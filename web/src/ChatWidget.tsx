import { ArrowUp, ArrowUpRight, MessageCircle, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import type { FormEvent, KeyboardEvent } from "react";
import { getContacts, sendQuestion } from "./api";
import type { Contacts, Reply } from "./api";

const examples = [
  ["Harga SSD Kingston", "SSD Kingston NV3 1TB berapa harganya?"],
  ["Jam buka toko", "Kapan toko buka?"],
] as const;

type Turn = { readonly question: string; readonly reply: Reply };
type PanelState =
  | { readonly kind: "ready" }
  | { readonly kind: "sending"; readonly question: string }
  | { readonly kind: "error"; readonly text: string };
type ContactState =
  | { readonly kind: "loading" | "error" }
  | { readonly kind: "loaded"; readonly contacts: Contacts };

function OperatorLinks({ state }: { readonly state: ContactState }) {
  if (state.kind === "loading") return <p className="muted">Memuat kontak operator…</p>;
  if (state.kind !== "loaded") return <p className="muted">Kontak operator tidak dapat dimuat. Tutup dan buka kembali chat untuk mencoba lagi.</p>;
  const { whatsapp, telegram } = state.contacts;
  if (!whatsapp && !telegram) return <p className="muted">Kontak operator belum dikonfigurasi untuk demo ini.</p>;
  return (
    <div className="handoff">
      <p>Lanjutkan dengan operator</p>
      <div className="operator-links">
        {whatsapp ? <a href={whatsapp} target="_blank" rel="noreferrer">WhatsApp <ArrowUpRight size={16} aria-hidden="true" /></a> : null}
        {telegram ? <a href={telegram} target="_blank" rel="noreferrer">Telegram <ArrowUpRight size={16} aria-hidden="true" /></a> : null}
      </div>
      <small>Pesan tidak disalin otomatis.</small>
    </div>
  );
}

export function ChatWidget() {
  const [open, setOpen] = useState(false);
  const [draft, setDraft] = useState("");
  const [turns, setTurns] = useState<readonly Turn[]>([]);
  const [state, setState] = useState<PanelState>({ kind: "ready" });
  const [contactState, setContactState] = useState<ContactState>({ kind: "loading" });
  const launcher = useRef<HTMLButtonElement>(null);
  const closeButton = useRef<HTMLButtonElement>(null);
  const input = useRef<HTMLInputElement>(null);
  const transcript = useRef<HTMLDivElement>(null);
  const request = useRef<AbortController | null>(null);
  const sending = state.kind === "sending";

  useEffect(() => {
    if (!open) return;
    closeButton.current?.focus();
    const controller = new AbortController();
    void getContacts(controller.signal).then(
      (contacts) => { if (!controller.signal.aborted) setContactState({ kind: "loaded", contacts }); },
      () => { if (!controller.signal.aborted) setContactState({ kind: "error" }); },
    );
    return () => controller.abort();
  }, [open]);

  useEffect(() => () => request.current?.abort(), []);

  useEffect(() => {
    const log = transcript.current;
    if (open && log) log.scrollTop = log.scrollHeight;
  }, [open, turns, state, contactState]);

  function close() {
    setOpen(false);
    launcher.current?.focus();
  }

  function handleEscape(event: KeyboardEvent<HTMLElement>) {
    if (event.key === "Escape") {
      event.preventDefault();
      close();
    }
  }

  async function send(value: string) {
    const question = value.trim();
    if (!question || request.current) return;
    const controller = new AbortController();
    request.current = controller;
    setDraft("");
    setState({ kind: "sending", question });
    try {
      const reply = await sendQuestion(question, controller.signal);
      setTurns((previous) => [...previous, { question, reply }]);
      setState({ kind: "ready" });
    } catch (error) {
      if (!(error instanceof Error)) throw error;
      if (controller.signal.aborted) return;
      setDraft(question);
      setState({ kind: "error", text: "Pesan belum berhasil diproses. Periksa koneksi, lalu coba lagi." });
    } finally {
      request.current = null;
    }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    input.current?.focus();
    void send(draft);
  }

  return (
    <div className="widget">
      {open ? (
        <section className="chat-panel" id="support-panel" aria-labelledby="support-title" onKeyDown={handleEscape}>
          <header className="chat-header">
            <div><h2 id="support-title">CS ByteKomputer</h2><p>Asisten AI</p></div>
            <button type="button" ref={closeButton} className="icon-button" onClick={close} aria-label="Tutup chat" title="Tutup chat"><X size={22} aria-hidden="true" /></button>
          </header>
          <div className="transcript" ref={transcript} role="log" aria-label="Percakapan" tabIndex={0}>
            <p className="bubble">Halo! Mau tanya harga, stok, atau kecocokan komponen?</p>
            {turns.length === 0 && state.kind === "ready" ? (
              <div className="suggestions">
                {examples.map(([label, question]) => <button key={question} type="button" onClick={() => { input.current?.focus(); void send(question); }}>{label}</button>)}
              </div>
            ) : null}
            {turns.map(({ question, reply }, index) => (
              <div className="turn" key={index}>
                <p className="bubble customer">{question}</p>
                <p className="bubble">{reply.text}</p>
                {reply.kind === "handoff" ? <OperatorLinks state={contactState} /> : null}
              </div>
            ))}
            {state.kind === "sending" ? (
              <>
                <p className="bubble customer">{state.question}</p>
                <p className="muted" role="status">Asisten sedang memeriksa katalog…</p>
              </>
            ) : null}
          </div>
          <form className="composer" onSubmit={submit} aria-busy={sending}>
            {state.kind === "error" ? <p className="form-error" role="alert">{state.text}</p> : null}
            <label htmlFor="question">Pesan</label>
            <div className="composer-row">
              <input id="question" ref={input} value={draft} maxLength={4000} readOnly={sending}
                placeholder="Tulis pertanyaanmu" autoComplete="off" onChange={(event) => setDraft(event.target.value)} />
              <button type="submit" aria-label="Kirim" title="Kirim" disabled={sending || !draft.trim()}><ArrowUp size={20} aria-hidden="true" /></button>
            </div>
            <small>Jangan masukkan data pribadi. Pertanyaan dikirim ke penyedia AI.</small>
          </form>
        </section>
      ) : null}
      <button type="button" className="launcher" ref={launcher} aria-expanded={open} aria-controls={open ? "support-panel" : undefined}
        onClick={() => { if (open) close(); else setOpen(true); }}>
        {open ? <X size={20} aria-hidden="true" /> : <MessageCircle size={20} aria-hidden="true" />}
        {open ? "Tutup panel" : "Chat dengan CS"}
      </button>
    </div>
  );
}

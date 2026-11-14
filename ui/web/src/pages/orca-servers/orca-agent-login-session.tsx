import { useState } from "react";
import { ExternalLink } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import type { OrcaLoginView } from "./hooks/use-orca-agent-login";
import { OrcaCopyField } from "./orca-copy-field";

interface OrcaAgentLoginSessionProps {
  session: OrcaLoginView;
  busy: boolean;
  onSend: (text: string) => Promise<void>;
}

export function OrcaAgentLoginSession({ session, busy, onSend }: OrcaAgentLoginSessionProps) {
  const { t } = useTranslation("orca-servers");
  const [text, setText] = useState("");
  const [showTail, setShowTail] = useState(false);

  async function submit(e: React.FormEvent) {
    e.preventDefault();
    const value = text.trim();
    if (!value) return;
    setText("");
    await onSend(value);
  }

  return (
    <div className="space-y-3">
      <p className="text-sm text-muted-foreground">{t(`login.state.${session.state}`)}</p>
      {session.url && (
        <div className="space-y-1.5">
          <a
            href={session.url}
            target="_blank"
            rel="noopener noreferrer"
            className="inline-flex items-center gap-1 text-sm text-primary underline"
          >
            <ExternalLink className="h-3.5 w-3.5" />
            {t("login.openLink")}
          </a>
          <OrcaCopyField value={session.url} />
        </div>
      )}
      {session.code && (
        <div className="space-y-1.5">
          <p className="text-xs text-muted-foreground">{t("login.deviceCode")}</p>
          <OrcaCopyField value={session.code} large />
        </div>
      )}
      {session.state === "awaiting_input" && (
        <form onSubmit={submit} className="flex gap-2">
          <Input
            type="password"
            value={text}
            onChange={(e) => setText(e.target.value)}
            maxLength={2048}
            autoComplete="off"
            placeholder={t("login.inputPlaceholder")}
            aria-label={t("login.inputPlaceholder")}
            className="text-base md:text-sm"
          />
          <Button type="submit" disabled={busy || !text.trim()}>
            {t("login.send")}
          </Button>
        </form>
      )}
      {session.tail && (
        <div>
          <button type="button" className="text-xs text-muted-foreground underline" onClick={() => setShowTail((v) => !v)}>
            {showTail ? t("login.hideOutput") : t("login.showOutput")}
          </button>
          {showTail && (
            <pre className="mt-1 max-h-48 overflow-auto rounded bg-muted p-2 text-xs whitespace-pre-wrap break-all">{session.tail}</pre>
          )}
        </div>
      )}
    </div>
  );
}

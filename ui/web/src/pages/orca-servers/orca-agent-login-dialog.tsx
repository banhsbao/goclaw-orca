import { useEffect, useRef, useState } from "react";
import { Trash2 } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { ConfirmDialog } from "@/components/shared/confirm-dialog";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogHeader, DialogTitle } from "@/components/ui/dialog";
import { toast } from "@/stores/use-toast-store";
import type { OrcaServer } from "./hooks/use-orca-servers";
import { useOrcaAgentLogin } from "./hooks/use-orca-agent-login";
import { OrcaAgentLoginSession } from "./orca-agent-login-session";
import { OrcaCopyField } from "./orca-copy-field";
import { agentSupportsLabel, fallbackLoginCommand, isLoginActive, LOGIN_AGENTS, type LoginAgent } from "./orca-agent-login-helpers";

interface OrcaAgentLoginDialogProps {
  server: OrcaServer;
  initialAgent?: LoginAgent;
  onOpenChange: (open: boolean) => void;
  onSucceeded: () => void;
  onRecheck: () => Promise<void>;
}

export function OrcaAgentLoginDialog({ server, initialAgent, onOpenChange, onSucceeded, onRecheck }: OrcaAgentLoginDialogProps) {
  const { t } = useTranslation("orca-servers");
  const login = useOrcaAgentLogin(server.id);
  const [agent, setAgent] = useState<LoginAgent>(initialAgent ?? "claude");
  const [label, setLabel] = useState("");
  const [rechecking, setRechecking] = useState(false);
  const [removeId, setRemoveId] = useState<string | null>(null);
  const notified = useRef<string | null>(null);

  const { session, error } = login;
  const active = isLoginActive(session?.state);
  const failed = session?.state === "failed" || session?.state === "expired" || (!!error && !session);
  const message = session?.error || error || (session ? t(`login.state.${session.state}`) : "");
  const command = session?.command || fallbackLoginCommand(agent, label);

  useEffect(() => {
    if (session?.state === "succeeded" && notified.current !== session.sessionId) {
      notified.current = session.sessionId;
      onSucceeded();
      void login.refreshAccounts();
    }
  }, [session, onSucceeded, login]);

  async function close() {
    if (active) await login.cancel();
    onOpenChange(false);
  }

  async function recheck() {
    setRechecking(true);
    try {
      await onRecheck();
    } finally {
      setRechecking(false);
    }
  }

  const accounts = login.accounts[agent]?.accounts ?? [];
  const canRemove = agentSupportsLabel(agent);

  return (
    <Dialog open onOpenChange={(v) => { if (!v) void close(); }}>
      <DialogContent className="sm:max-w-lg">
        <DialogHeader>
          <DialogTitle>{t("login.title", { label: server.label })}</DialogTitle>
          <DialogDescription>{t("login.description")}</DialogDescription>
        </DialogHeader>

        <div className="mt-4 space-y-4">
          {!session && (
            <>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-4">
                {LOGIN_AGENTS.map((a) => (
                  <Button key={a} type="button" size="sm" variant={a === agent ? "default" : "outline"} onClick={() => setAgent(a)} className="font-mono">
                    {a}
                  </Button>
                ))}
              </div>
              {canRemove && (
                <div className="space-y-1.5">
                  <Label htmlFor="orca-login-label">{t("login.label")}</Label>
                  <Input id="orca-login-label" value={label} onChange={(e) => setLabel(e.target.value)} maxLength={64} autoComplete="off" className="text-base md:text-sm" />
                </div>
              )}
              {canRemove && accounts.length > 0 && (
                <ul className="space-y-1 text-sm">
                  {accounts.map((a) => (
                    <li key={a.id} className="flex items-center justify-between gap-2">
                      <span className="min-w-0 truncate">{a.label || a.email || a.id}</span>
                      <Button type="button" variant="ghost" size="sm" onClick={() => setRemoveId(a.id)} aria-label={t("login.removeAccount")}>
                        <Trash2 className="h-3.5 w-3.5" />
                      </Button>
                    </li>
                  ))}
                </ul>
              )}
            </>
          )}

          {session && <OrcaAgentLoginSession session={session} busy={login.busy} onSend={login.sendInput} />}
          {!session && error && <p className="text-sm text-destructive">{error}</p>}

          {failed && (
            <div className="space-y-2 rounded-md border p-3">
              {session && message && <p className="text-sm text-destructive">{message}</p>}
              <p className="text-xs text-muted-foreground">{t("login.fallbackHint")}</p>
              <OrcaCopyField value={command} />
              <Button type="button" variant="outline" size="sm" disabled={rechecking} onClick={recheck}>
                {t("login.recheck")}
              </Button>
            </div>
          )}
        </div>

        <DialogFooter className="mt-6">
          {session && !active && (
            <Button type="button" variant="outline" onClick={login.reset}>
              {t("login.again")}
            </Button>
          )}
          <Button type="button" variant="outline" onClick={() => void close()}>
            {active ? t("login.cancel") : t("login.close")}
          </Button>
          {!session && (
            <Button type="button" disabled={login.busy} onClick={() => void login.start(agent, label)}>
              {t("login.start")}
            </Button>
          )}
        </DialogFooter>

        {removeId && (
          <ConfirmDialog
            open
            onOpenChange={() => setRemoveId(null)}
            title={t("login.removeTitle")}
            description={t("login.removeDescription", { agent })}
            confirmLabel={t("actions.delete")}
            variant="destructive"
            onConfirm={async () => {
              const id = removeId;
              setRemoveId(null);
              try {
                await login.removeAccount(agent, id);
                onSucceeded();
              } catch (err) {
                toast.error(t("login.removeFailed"), err instanceof Error ? err.message : "");
              }
            }}
          />
        )}
      </DialogContent>
    </Dialog>
  );
}

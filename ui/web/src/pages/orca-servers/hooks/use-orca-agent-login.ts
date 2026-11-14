import { useCallback, useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useHttp } from "@/hooks/use-ws";
import { isLoginActive, LOGIN_POLL_INTERVAL, type LoginAgent, type LoginState } from "../orca-agent-login-helpers";

export interface OrcaLoginView {
  sessionId: string;
  agent: string;
  state: LoginState;
  url?: string;
  code?: string;
  promptsInput: boolean;
  tail: string;
  error?: string;
  command: string;
}

export interface OrcaAccount {
  id: string;
  label?: string;
  email?: string;
}

export interface OrcaAgentAccounts {
  accounts: OrcaAccount[];
  activeAccountId?: string;
  signedIn: boolean;
}

type AccountsResponse = { agents?: Partial<Record<LoginAgent, OrcaAgentAccounts>> };

const BASE = "/v1/orca-servers";

function errMsg(err: unknown) {
  return err instanceof Error ? err.message : String(err);
}

export function useOrcaAgentLogin(serverId: string) {
  const http = useHttp();
  const queryClient = useQueryClient();
  const [sessionId, setSessionId] = useState<string | null>(null);
  const [startError, setStartError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const accountsKey = ["orcaAccounts", serverId] as const;
  const sessionKey = ["orcaLogin", serverId, sessionId] as const;

  const accountsQuery = useQuery({
    queryKey: accountsKey,
    queryFn: () => http.get<AccountsResponse>(`${BASE}/${serverId}/accounts`),
    retry: false,
  });

  const sessionQuery = useQuery({
    queryKey: sessionKey,
    enabled: !!sessionId,
    queryFn: () => http.get<OrcaLoginView>(`${BASE}/${serverId}/logins/${sessionId}`),
    refetchInterval: (q) => (isLoginActive(q.state.data?.state) ? LOGIN_POLL_INTERVAL : false),
    retry: false,
  });

  const session = sessionId ? sessionQuery.data : undefined;
  const pollError = sessionId && sessionQuery.error ? errMsg(sessionQuery.error) : null;

  const start = useCallback(
    async (agent: LoginAgent, label: string) => {
      setBusy(true);
      setStartError(null);
      try {
        const body = label.trim() ? { agent, label: label.trim() } : { agent };
        const view = await http.post<OrcaLoginView>(`${BASE}/${serverId}/logins`, body);
        queryClient.setQueryData(["orcaLogin", serverId, view.sessionId], view);
        setSessionId(view.sessionId);
      } catch (err) {
        setStartError(errMsg(err));
      } finally {
        setBusy(false);
      }
    },
    [http, queryClient, serverId],
  );

  const sendInput = useCallback(
    async (text: string) => {
      if (!sessionId) return;
      setBusy(true);
      try {
        await http.post(`${BASE}/${serverId}/logins/${sessionId}/input`, { text });
        await sessionQuery.refetch();
      } catch (err) {
        setStartError(errMsg(err));
      } finally {
        setBusy(false);
      }
    },
    [http, serverId, sessionId, sessionQuery],
  );

  const cancel = useCallback(async () => {
    const active = session && isLoginActive(session.state) ? sessionId : null;
    if (!active) return;
    await http.delete(`${BASE}/${serverId}/logins/${active}`).catch(() => undefined);
  }, [http, serverId, session, sessionId]);

  const reset = useCallback(() => {
    setSessionId(null);
    setStartError(null);
  }, []);

  const removeAccount = useCallback(
    async (agent: LoginAgent, accountId: string) => {
      await http.delete(`${BASE}/${serverId}/accounts/${agent}/${encodeURIComponent(accountId)}`);
      await queryClient.invalidateQueries({ queryKey: accountsKey });
    },
    [http, queryClient, serverId],
  );

  const refreshAccounts = useCallback(
    () => queryClient.invalidateQueries({ queryKey: accountsKey }),
    [queryClient, serverId],
  );

  return {
    accounts: accountsQuery.data?.agents ?? {},
    session,
    error: startError ?? pollError,
    busy,
    start,
    sendInput,
    cancel,
    reset,
    removeAccount,
    refreshAccounts,
  };
}

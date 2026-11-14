import { useQuery } from "@tanstack/react-query";
import { useHttp } from "@/hooks/use-ws";
import type { LoginAgent } from "../orca-agent-login-helpers";
import type { OrcaRateLimit } from "../orca-quota-helpers";
import type { OrcaAgentAccounts } from "./use-orca-agent-login";

interface QuotaResponse {
  agents?: Partial<Record<LoginAgent, OrcaAgentAccounts>>;
  rateLimits?: Partial<Record<LoginAgent, OrcaRateLimit>>;
}

export function useOrcaQuotas(serverId: string) {
  const http = useHttp();
  const query = useQuery({
    queryKey: ["orcaQuotas", serverId],
    queryFn: () => http.get<QuotaResponse>(`/v1/orca-servers/${serverId}/accounts`),
    retry: false,
    gcTime: 0,
    refetchOnWindowFocus: false,
  });

  return {
    agents: query.data?.agents ?? {},
    rateLimits: query.data?.rateLimits ?? {},
    loading: query.isLoading,
    fetching: query.isFetching,
    error: query.error ? (query.error instanceof Error ? query.error.message : String(query.error)) : null,
    refresh: () => query.refetch(),
  };
}

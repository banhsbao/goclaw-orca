import { Check, Copy } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Button } from "@/components/ui/button";
import { useClipboard } from "@/hooks/use-clipboard";

interface OrcaCopyFieldProps {
  value: string;
  large?: boolean;
}

export function OrcaCopyField({ value, large }: OrcaCopyFieldProps) {
  const { t } = useTranslation("orca-servers");
  const { copied, copy } = useClipboard();
  return (
    <div className="flex items-center gap-2">
      <code className={"min-w-0 flex-1 break-all rounded bg-muted px-2 py-1.5 font-mono " + (large ? "text-lg tracking-widest" : "text-xs")}>
        {value}
      </code>
      <Button type="button" variant="outline" size="sm" onClick={() => copy(value)} aria-label={t("login.copy")}>
        {copied ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
      </Button>
    </div>
  );
}

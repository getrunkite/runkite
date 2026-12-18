import { useState } from "react";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Button } from "../components/ui/button";
import { Badge } from "../components/ui/badge";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import { examples, runExample } from "../lib/approvalEvidence";

type Result = Awaited<ReturnType<typeof runExample>>;

function Finding({ title, value, expected }: { title: string; value: string; expected: boolean }) {
  return <div className="space-y-2">
    <dt className="text-sm text-muted-foreground">{title}</dt>
    <dd><Badge variant={expected ? "secondary" : "warning"}>{value}</Badge></dd>
  </div>;
}

export function ApprovalEvidence() {
  const [phase, setPhase] = useState<"idle" | "checking" | "ready" | "error">("idle");
  const [results, setResults] = useState<Result[]>([]);
  const [selected, setSelected] = useState(0);
  const result = results[selected];

  async function check() {
    setPhase("checking");
    try {
      const reports = await Promise.all(examples.map(example => runExample(example.id)));
      // Do not explain modified examples if the original itself failed verification.
      if (!reports[0].bound || reports[0].checkpoint !== "Matches") {
        setPhase("error");
        return;
      }
      setResults(reports);
      setPhase("ready");
    } catch {
      setPhase("error");
    }
  }

  return (
    <div className="max-w-4xl space-y-5">
      <PageHeader
        title="Approval evidence"
        subtitle="Compare a changed vote, simulated key revocation and an older receipt."
        actions={<DocsLink href={supportPage("admin-guide.html#approval-evidence")}>Example guide</DocsLink>}
      />
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <CardTitle>Publish a document</CardTitle>
            <Badge variant="outline">Synthetic example</Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-3 text-sm">
          <p>A virtual authenticator signed a challenge tied to one vote. A separate test key signed two checkpoints
            for the same evidence. Both public keys and the expected latest receipt ship with this example.</p>
          <p className="text-muted-foreground">
            These local checks use no personal passkey or live approval. They cannot establish device
            identity or human intent. No independent archive is connected.
          </p>
          <Button
            aria-disabled={phase === "checking"}
            onClick={() => {
              if (phase === "checking") return;
              if (phase === "ready") {
                setPhase("idle");
                setSelected(0);
                setResults([]);
              } else void check();
            }}
          >
            {phase === "ready" ? "Reset example" : phase === "checking" ? "Checking signatures…" : "Run local checks"}
          </Button>
          {phase === "error" && (
            <p role="alert">Checks unavailable. Use a browser with Web Crypto over HTTPS or localhost.
              If this persists, check the Admin build. No result is available.</p>
          )}
        </CardContent>
      </Card>

      {result && (
        <section aria-label="Compare evidence" className="space-y-4">
          <h2 className="text-lg font-semibold">Compare scenarios</h2>
          <div role="group" aria-label="Scenario" className="grid grid-cols-2 gap-2 lg:grid-cols-4">
            {examples.map(({ label, id }, index) => (
              <Button key={id} variant={index === selected ? "default" : "outline"} size="sm"
                className="h-auto min-h-10 whitespace-normal px-2" aria-pressed={index === selected} onClick={() => setSelected(index)}>{label}</Button>
            ))}
          </div>
          <div role="status" aria-atomic="true" className="space-y-4 rounded-sm border p-4">
            <dl className="grid gap-4 sm:grid-cols-3">
              <Finding title="Signed vote" expected={result.bound} value={result.bound ? "Matches" : "Does not match"} />
              <Finding title="Key and challenge" expected={result.current === "Fresh in example"} value={result.current} />
              <Finding title="Witness checkpoint" expected={result.checkpoint === "Matches"} value={result.checkpoint} />
            </dl>
            <p className="text-sm">{examples[selected].explanation}</p>
          </div>
          <p className="text-sm text-muted-foreground">
            One vote cannot meet the two-reviewer rule. Key status, time and replay are simulated.
            This exercise grants no authority. Existing Runkite evidence exports remain unsigned.
          </p>
          <details className="text-sm">
            <summary className="cursor-pointer font-medium">Inspect vote and checkpoint</summary>
            <dl className="mt-3 grid gap-3 text-sm">
              <div><dt>Collection marked complete</dt><dd>{result.complete ? "Yes" : "No"}</dd></div>
              <div><dt>Checkpoint sequence</dt><dd>{result.sequence ?? "Missing"} (expected 2)</dd></div>
              <div><dt>Evidence SHA-256</dt><dd className="break-all text-muted-foreground">{result.digest}</dd></div>
              <div><dt>Recorded SHA-256</dt><dd className="break-all text-muted-foreground">{result.recorded ?? "Missing"}</dd></div>
            </dl>
            <p className="mt-3">Sample vote fields</p>
            <pre className="mt-3 whitespace-pre-wrap break-all rounded-sm bg-muted p-3 text-xs font-[ui-monospace,monospace]">{JSON.stringify(result.vote, null, 2)}</pre>
          </details>
        </section>
      )}
    </div>
  );
}

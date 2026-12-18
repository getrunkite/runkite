import { useState } from "react";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import { scenarios } from "../lib/modelGateway";

export function ModelGateway() {
  const [selected, select] = useState(scenarios[0]);
  const steps = [
    ["Runkite admission", selected.admission],
    ["LiteLLM response", selected.gateway],
    ["Stream", selected.stream],
    ["Recorded tokens", selected.usage],
    ["Estimated USD", selected.estimate],
  ];

  return (
    <div className="max-w-5xl space-y-5">
      <PageHeader
        title="Model gateway"
        subtitle="Follow a streamed reply from run admission to the usage record."
        actions={<DocsLink href={supportPage("finops.html#model-gateway")}>Gateway guide</DocsLink>}
      />
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <CardTitle>Compare requests</CardTitle>
            <Badge variant="outline">Recorded pilot</Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-5 text-sm">
          <p>Start with Usage requested and SDK defaults. Both returned the same text.
            See which one left enough information to estimate the cost.</p>
          <div role="group" aria-label="Request scenario" className="grid grid-cols-2 gap-2 lg:grid-cols-5">
            {scenarios.map(item => (
              <Button key={item.id} size="sm" variant={selected === item ? "default" : "outline"}
                aria-pressed={selected === item} onClick={() => select(item)}
                className="h-auto min-h-10 whitespace-normal px-2 last:col-span-2 lg:last:col-span-1">
                {item.label}
              </Button>
            ))}
          </div>
          <div role="status" aria-atomic="true" className="space-y-4 [overflow-wrap:anywhere]">
            <h2 className="flex flex-wrap items-center gap-2 font-semibold">
              {selected.label}
              <Badge variant="secondary">{selected.tenant}</Badge>
            </h2>
            <dl className="grid gap-px overflow-hidden rounded-md border bg-border sm:grid-cols-2 xl:grid-cols-5">
              {steps.map(([name, value], index) => (
                <div key={name} className="bg-background p-3 sm:last:col-span-2 xl:last:col-span-1">
                  <dt className="text-xs text-muted-foreground">{index + 1}. {name}</dt>
                  <dd className="mt-1 font-medium tabular-nums">{value}</dd>
                </div>
              ))}
            </dl>
            <p>{selected.explanation}</p>
            <div className="rounded-md bg-muted p-4">
              <h3 className="mb-1 font-medium">What to check</h3>
              <p>{selected.action}</p>
            </div>
          </div>
        </CardContent>
      </Card>
      <p className="text-sm text-muted-foreground">
        These local examples used Python OpenAI Agents 0.24.0, Chat Completions, LiteLLM 1.109.5,
        a simulated model and fictional prices. Choosing a case makes no live request and changes no settings.
      </p>
    </div>
  );
}

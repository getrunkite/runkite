import { useEffect, useReducer, useRef } from "react";
import { Eye, Monitor, Plus } from "lucide-react";
import { DocsLink, PageHeader, supportPage } from "../components/common";
import { Badge } from "../components/ui/badge";
import { Button } from "../components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "../components/ui/card";
import {
  activities, activityLimit, activityReport, activityTotal, codingActivity,
  outcomes, outcomeTotal, previewMinutes,
} from "../lib/codingActivity";

export function CodingActivity() {
  const [preview, dispatch] = useReducer(codingActivity, null);
  const expires = preview?.expires;
  const start = useRef<HTMLButtonElement>(null);
  const stop = useRef<HTMLButtonElement>(null);
  const example = useRef<HTMLButtonElement>(null);
  const status = useRef<HTMLSpanElement>(null);
  const mode = preview?.mode;
  const launcher = useRef<typeof mode>(undefined);

  useEffect(() => {
    if (expires === undefined) {
      // A timer can expire while focus is in the header or the search dialog.
      if (launcher.current && document.activeElement === document.body) {
        (launcher.current === "manual" ? start : example).current?.focus();
      }
      launcher.current = undefined;
      return;
    }
    launcher.current = mode;
    stop.current?.focus();
    const clear = () => dispatch({ type: "clear" });
    const checkTime = () => { if (Date.now() >= expires) clear(); };
    const restore = (event: PageTransitionEvent) => { if (event.persisted) clear(); };
    const timer = window.setTimeout(clear, Math.max(0, expires - Date.now()));
    window.addEventListener("pagehide", clear);
    window.addEventListener("pageshow", restore);
    document.addEventListener("visibilitychange", checkTime);
    return () => {
      window.clearTimeout(timer);
      window.removeEventListener("pagehide", clear);
      window.removeEventListener("pageshow", restore);
      document.removeEventListener("visibilitychange", checkTime);
    };
  }, [expires, mode]);

  const manual = preview?.mode === "manual";
  const total = preview ? activityTotal(preview.counts) : 0;
  const full = total >= activityLimit;
  useEffect(() => {
    if (full) status.current?.focus();
  }, [full]);
  const failed = preview ? outcomeTotal(preview.counts, "failed") : 0;
  const unknown = preview ? outcomeTotal(preview.counts, "unknown") : 0;

  return (
    <div className="max-w-4xl space-y-5">
      <PageHeader
        title="Coding activity"
        subtitle="Explore what a count of coding tasks can tell you without sharing the code."
        actions={<DocsLink href={supportPage("admin-guide.html#coding-activity")}>Preview guide</DocsLink>}
      />
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <Monitor aria-hidden="true" className="size-4 text-muted-foreground" />
            <CardTitle>Local preview</CardTitle>
            <Badge role="status" variant={preview ? "warning" : "muted"}>
              {manual ? "Manual entry" : preview ? "Example only" : <>Off<span className="sr-only">. No counts retained.</span></>}
            </Badge>
          </div>
        </CardHeader>
        <CardContent className="space-y-4 text-sm">
          <p>Runkite never connects to your editor or reads files here. The counts stay in this tab.
            This preview sends no report and creates no run or audit record.</p>
          {!preview ? (
            <>
              <p className="text-muted-foreground">
                Count up to {activityLimit} tasks by hand during a {previewMinutes}-minute preview.
                You can stop and clear at any time. Leaving this page or reloading clears the counts.
                To explore without entering anything, view the read-only example.
              </p>
              <div className="flex flex-wrap gap-2">
                <Button ref={start} onClick={() => dispatch({ type: "manual", now: Date.now() })}>
                  Start local preview
                </Button>
                <Button ref={example} variant="outline" onClick={() => dispatch({ type: "example", now: Date.now() })}>
                  <Eye aria-hidden="true" /> View example
                </Button>
              </div>
            </>
          ) : (
            <div className="flex flex-wrap items-center gap-3">
              <Button ref={stop} variant="outline" onClick={() => dispatch({ type: "clear" })}>
                Stop and clear
              </Button>
              <span className="text-xs text-muted-foreground">Clears after {previewMinutes} minutes or when you leave this page.</span>
            </div>
          )}
        </CardContent>
      </Card>

      {preview && (
        <section aria-label="Activity counts" className="space-y-4">
          <div className="flex flex-wrap items-baseline justify-between gap-2">
            <h2 className="text-lg font-semibold">{manual ? "Count a task" : "Example session"}</h2>
            <span ref={status} tabIndex={-1} role="status" className="text-sm tabular-nums text-muted-foreground">
              {manual ? `${total} of ${activityLimit} tasks${full ? ". Limit reached. Stop and clear to start again." : ""}` : `${total} sample tasks`}
            </span>
          </div>
          <p className="text-sm text-muted-foreground">
            {manual
              ? "Select a cell to add one task. Use Unknown when you have no result. Nothing is counted automatically."
              : "One edit completed. Of three checks, one completed, one failed and one has no known result."}
          </p>
          <table className="w-full table-fixed text-center text-xs tabular-nums sm:text-sm">
            <caption className="sr-only">Task counts by activity and outcome</caption>
            <thead>
              <tr className="text-muted-foreground">
                <th scope="col" className="w-[21%] text-left font-medium">Task</th>
                {outcomes.map(outcome => <th scope="col" key={outcome} className="pb-2 font-medium capitalize">{outcome}</th>)}
              </tr>
            </thead>
            <tbody>
              {activities.map(activity => (
                <tr key={activity} className="border-t">
                  <th scope="row" className="py-3 text-left font-medium capitalize">{activity}</th>
                  {outcomes.map(outcome => {
                    const count = preview.counts[activity][outcome];
                    return (
                      <td key={outcome} className="px-0.5 py-1 sm:px-1.5">
                        {manual ? (
                          <Button variant="outline" className="h-11 w-full gap-1 px-1" disabled={full}
                            aria-label={`Add one ${activity}, ${outcome}. Current count ${count}`}
                            onClick={() => dispatch({ type: "add", activity, outcome, now: Date.now() })}>
                            {count}<Plus aria-hidden="true" className="text-muted-foreground" />
                          </Button>
                        ) : count}
                      </td>
                    );
                  })}
                </tr>
              ))}
            </tbody>
          </table>
          <div className="space-y-1 rounded-sm border-l-2 border-primary bg-muted/50 p-4 text-sm">
            <p className="font-medium">{failed} failed · {unknown} unknown</p>
            <p>{failed || unknown
              ? "Check the original results before relying on this work. A completed task cannot resolve another task’s missing result."
              : "These counts cannot establish that a change was safe, approved or tested."}</p>
          </div>
          <details className="text-sm">
            <summary className="cursor-pointer font-medium">Inspect report fields</summary>
            <pre className="mt-2 overflow-auto rounded-sm bg-muted p-3 text-xs font-[ui-monospace,monospace]">{JSON.stringify(activityReport(preview), null, 2)}</pre>
          </details>
        </section>
      )}
    </div>
  );
}

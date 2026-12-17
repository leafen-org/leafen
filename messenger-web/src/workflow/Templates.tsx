// Workflows to begin with, as cards; one pressed is set up as Slack's are
// (TemplateSetup.tsx), made only as it is published.
import { useState } from "react";

import * as I from "../icons";
import type { Words } from "../words";
import { TEMPLATES, type Spec } from "./starters";
import { TemplateSetup } from "./TemplateSetup";

export default function Templates(props: {
  t: Words;
  language: string;
  people: { id: string; name: string }[];
  names: Record<string, string>;
  channels: { id: string; name: string; placeName?: string }[];
  say: (text: string) => void;
  onMade: (id: string) => void;
  onManage: () => void;
}) {
  const { t } = props;
  const [setting, setSetting] = useState<Spec | null>(null);
  return (
    <>
      <div className="m-list-template-cards m-wf-templates">
        {TEMPLATES.map((one) => (
          <button key={one.key} type="button" onClick={() => setSetting(one)}>
            <I.Workflow size={24} />
            <strong>{t(one.title)}</strong>
            <small>{t(one.about)}</small>
          </button>
        ))}
      </div>
      {setting && <TemplateSetup {...props} spec={setting} onClose={() => setSetting(null)} onOpen={(id) => (setSetting(null), props.onMade(id))} onManage={() => (setSetting(null), props.onManage())} />}
    </>
  );
}

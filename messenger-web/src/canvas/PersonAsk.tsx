// "사용자 프로필 추가": a person found by name, their card put in the canvas.
import { useContext, useEffect, useRef, useState } from "react";

import { Confirm } from "../Confirm";
import { SelectField } from "../SelectField";
import { Avatar } from "../ui";
import { PeopleContext } from "../usePeople";
import type { Words } from "../words";

export function PersonAsk({ t, onClose, onPick }: { t: Words; onClose: () => void; onPick: (id: string) => void }) {
  const { users } = useContext(PeopleContext);
  const [picked, setPicked] = useState("");
  // Its field takes the name at once.
  const field = useRef<HTMLDivElement>(null);
  useEffect(() => field.current?.querySelector("input")?.focus(), []);
  const people = Object.values(users).filter((one) => !one.deleted && !one.is_bot).map((one) => ({ value: one.id, label: one.name || one.real_name || one.id }));
  return (
    <Confirm t={t} roomy className="m-person-ask" title={t("canvasPersonAdd")} no={t("close")} yes={t("insertWord")} off={!picked} onClose={onClose} onYes={() => (onClose(), onPick(picked))}>
      <div ref={field}>
        <SelectField label={t("canvasPersonFind")} placeholder={t("canvasPersonFind")} search value={picked} onChange={setPicked}
          options={people.map((one) => ({ ...one, icon: <Avatar name={one.label} size={20} id={one.value} /> }))} />
      </div>
    </Confirm>
  );
}

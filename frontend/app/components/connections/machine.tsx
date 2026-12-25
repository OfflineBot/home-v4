import { useEffect, useState } from "react";
import { ExpandableBlock } from "../block";
import { Icon } from "../icons";
import {
  Field,
  buttonClass,
  fieldGridClass,
  inputClass,
  primaryButtonClass,
} from "../setting-row";
import { useSubmission } from "../use-submission";
import { AddDeviceForm, ConnectedCount, RemoveDevice } from "./device";
import {
  defaultSSHPort,
  defaultWakeOnLanPort,
  type Machine,
} from "../../lib/machine";
import { navColor } from "../../lib/nav";
import { ipv4Pattern, macPattern } from "../../lib/network";

type MachineConnectionProps = {
  machines: Machine[];
};

export function MachineConnection({ machines }: MachineConnectionProps) {
  return (
    <ExpandableBlock
      title="Machine"
      icon="machine"
      color={navColor("machine")}
      summary={<ConnectedCount count={machines.length} />}
    >
      {machines.length > 0 && (
        <ul className="flex flex-col divide-y divide-ui-border-soft">
          {machines.map((machine) => (
            <MachineRow key={machine.id} machine={machine} />
          ))}
        </ul>
      )}

      <AddDeviceForm label="Add machine" intent="add-machine">
        <MachineFields />
      </AddDeviceForm>
    </ExpandableBlock>
  );
}

function MachineRow({ machine }: { machine: Machine }) {
  const [editing, setEditing] = useState(false);

  return (
    <li className="flex flex-col gap-3 py-3 first:pt-0 last:pb-0">
      <div className="flex items-center gap-3">
        <span className="grid size-9 shrink-0 place-items-center rounded-full border border-ui-border text-[var(--accent)]">
          <Icon name="machine" className="size-5" />
        </span>

        <span className="min-w-0 flex-1">
          <span className="block truncate text-sm font-medium text-ui-fg">
            {machine.name}
          </span>
          <span className="block truncate font-mono text-xs text-ui-fg-muted">
            {`${machine.mac} · ${machine.username}@${machine.ip}:${machine.ssh_port}`}
          </span>
        </span>

        <button
          type="button"
          onClick={() => setEditing((open) => !open)}
          className={buttonClass}
        >
          {editing ? "Cancel" : "Edit"}
        </button>
        <RemoveDevice id={machine.id} intent="delete-machine" />
      </div>

      {editing && (
        <EditMachineForm machine={machine} onDone={() => setEditing(false)} />
      )}
    </li>
  );
}

function EditMachineForm({
  machine,
  onDone,
}: {
  machine: Machine;
  onDone: () => void;
}) {
  const { fetcher, busy, toast } = useSubmission();

  useEffect(() => {
    if (fetcher.state === "idle" && fetcher.data?.ok) onDone();
  }, [fetcher.state, fetcher.data, onDone]);

  return (
    <fetcher.Form method="post">
      <input type="hidden" name="id" value={machine.id} />
      <div className={fieldGridClass}>
        <MachineFields machine={machine} />
      </div>
      <button
        type="submit"
        name="intent"
        value="update-machine"
        disabled={busy}
        className={`${primaryButtonClass} mt-3`}
      >
        {busy ? "Saving…" : "Save"}
      </button>
      {toast}
    </fetcher.Form>
  );
}

function MachineFields({ machine }: { machine?: Machine }) {
  return (
    <>
      <Field label="Name" className="sm:col-span-2">
        <input
          name="name"
          required
          defaultValue={machine?.name}
          autoComplete="off"
          className={inputClass}
        />
      </Field>
      <Field label="MAC address">
        <input
          name="mac"
          required
          pattern={macPattern}
          defaultValue={machine?.mac}
          autoComplete="off"
          spellCheck={false}
          className={`${inputClass} font-mono`}
        />
      </Field>
      <Field label="IP address">
        <input
          name="ip"
          required
          pattern={ipv4Pattern}
          defaultValue={machine?.ip}
          inputMode="decimal"
          autoComplete="off"
          className={`${inputClass} font-mono`}
        />
      </Field>
      <Field label="Broadcast address">
        <input
          name="broadcast"
          required
          pattern={ipv4Pattern}
          defaultValue={machine?.broadcast}
          inputMode="decimal"
          autoComplete="off"
          className={`${inputClass} font-mono`}
        />
      </Field>
      <Field label="SSH user">
        <input
          name="username"
          required
          defaultValue={machine?.username}
          autoComplete="off"
          spellCheck={false}
          className={inputClass}
        />
      </Field>
      <Field label="SSH port">
        <input
          name="ssh_port"
          type="number"
          required
          min={1}
          max={65535}
          defaultValue={machine?.ssh_port ?? defaultSSHPort}
          className={inputClass}
        />
      </Field>
      <Field label="Wake on LAN port">
        <input
          name="wake_on_lan_port"
          type="number"
          required
          min={1}
          max={65535}
          defaultValue={machine?.wake_on_lan_port ?? defaultWakeOnLanPort}
          className={inputClass}
        />
      </Field>
    </>
  );
}

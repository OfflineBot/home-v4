const { allLights, call, lightIDs, listLights, listPresets } = require("../../shared/home");

class HomeV4Lights {
  constructor() {
    this.description = {
      displayName: "Home: Lights",
      name: "homeV4Lights",
      icon: "file:lights.svg",
      group: ["output"],
      version: 1,
      subtitle: '={{$parameter["operation"]}}',
      description: "Switch your lights on or off, run a scene, arm a sleep timer, set brightness or apply a preset",
      defaults: { name: "Lights" },
      inputs: ["main"],
      outputs: ["main"],
      credentials: [{ name: "homeV4Api", required: true }],
      properties: [
        {
          displayName: "Operation",
          name: "operation",
          type: "options",
          noDataExpression: true,
          options: [
            { name: "Turn On", value: "on", action: "Turn a light on" },
            { name: "Turn Off", value: "off", action: "Turn a light off" },
            { name: "Toggle", value: "toggle", action: "Toggle a light" },
            { name: "Set Brightness", value: "brightness", action: "Set the brightness of a light" },
            { name: "Set Color", value: "color", action: "Set the color of a light" },
            { name: "Apply Preset", value: "preset", action: "Apply a WLED preset" },
            { name: "Get State", value: "state", action: "Get the state of a light" },
            { name: "Run Scene", value: "scene", action: "Switch the whole room to a scene" },
            { name: "Sleep Timer", value: "sleep", action: "Let the lights switch themselves off later" },
            { name: "Stop Sleep Timer", value: "sleepCancel", action: "Take back a running sleep timer" },
            { name: "Get Room", value: "room", action: "Get the scene and the timers of the whole room" },
          ],
          default: "on",
        },
        {
          displayName: "Scene",
          name: "scene",
          type: "options",
          options: [
            { name: "Lights On", value: "all", description: "Everything on, strips and plugs" },
            { name: "Lights Off", value: "off", description: "Everything off" },
            { name: "LED", value: "led", description: "Only the WLED strips" },
            { name: "No LED", value: "no_led", description: "Everything but the strips" },
          ],
          default: "off",
          displayOptions: { show: { operation: ["scene"] } },
        },
        {
          displayName: "Minutes",
          name: "sleepMinutes",
          type: "number",
          typeOptions: { minValue: 1, maxValue: 255 },
          default: 4,
          description: "The countdown runs on the devices, so a restart here cannot leave the room lit",
          displayOptions: { show: { operation: ["sleep"] } },
        },
        {
          displayName: "Fade Out",
          name: "sleepFade",
          type: "boolean",
          default: true,
          description: "Whether the strips dim down over the whole time instead of dropping out at the end",
          displayOptions: { show: { operation: ["sleep"] } },
        },
        {
          displayName: "Plugs",
          name: "sleepShelly",
          type: "options",
          options: [
            { name: "Off at the End", value: "after", description: "The plug counts down with the strips" },
            { name: "Off Right Away", value: "before", description: "The plug drops out at once and the strips fade alone" },
          ],
          default: "after",
          description: "A plug cannot dim, so it either goes off at the start or at the end",
          displayOptions: { show: { operation: ["sleep"] } },
        },
        {
          displayName: "Light",
          name: "light",
          type: "options",
          typeOptions: { loadOptionsMethod: "getLights" },
          default: "",
          required: true,
          description: "One light, or all of them at once. Lights are managed under Settings → Connections",
          displayOptions: { hide: { operation: ["scene", "sleep", "sleepCancel", "room"] } },
        },
        {
          displayName: "Brightness (%)",
          name: "brightness",
          type: "number",
          typeOptions: { minValue: 1, maxValue: 100 },
          default: 100,
          displayOptions: { show: { operation: ["on", "brightness", "color"] } },
        },
        {
          displayName: "Color",
          name: "color",
          type: "color",
          default: "#ffb86b",
          displayOptions: { show: { operation: ["color"] } },
        },
        {
          displayName: "Preset",
          name: "preset",
          type: "options",
          typeOptions: { loadOptionsMethod: "getPresets", loadOptionsDependsOn: ["light"] },
          default: "",
          required: true,
          displayOptions: { show: { operation: ["preset"] }, hide: { light: [allLights] } },
        },
        {
          displayName: "Preset Number",
          name: "presetNumber",
          type: "number",
          typeOptions: { minValue: 1 },
          default: 1,
          required: true,
          description: "Presets are stored per device, so with every light the number is used as it is",
          displayOptions: { show: { operation: ["preset"], light: [allLights] } },
        },
      ],
    };

    this.methods = { loadOptions: { getLights: listLights, getPresets: listPresets } };
  }

  async execute() {
    const items = this.getInputData();
    const results = [];

    for (let index = 0; index < items.length; index++) {
      const operation = this.getNodeParameter("operation", index);
      const pairedItem = { item: index };

      // the room operations switch every light in one request, so a workflow
      // needs no loop and no light of its own
      if (operation === "room") {
        results.push({ json: await call(this, "GET", "/api/integration/lights/scene"), pairedItem });
        continue;
      }
      if (operation === "scene") {
        const scene = String(this.getNodeParameter("scene", index));
        results.push({ json: await call(this, "POST", "/api/integration/lights/scene", { body: { scene } }), pairedItem });
        continue;
      }
      if (operation === "sleep") {
        const body = {
          minutes: Number(this.getNodeParameter("sleepMinutes", index)),
          fade: this.getNodeParameter("sleepFade", index) === true,
          shelly: String(this.getNodeParameter("sleepShelly", index)),
        };
        results.push({ json: await call(this, "POST", "/api/integration/lights/sleep", { body }), pairedItem });
        continue;
      }
      if (operation === "sleepCancel") {
        results.push({ json: await call(this, "POST", "/api/integration/lights/sleep/cancel"), pairedItem });
        continue;
      }

      const choice = String(this.getNodeParameter("light", index));
      const targets = choice === allLights ? await lightIDs(this) : [choice];

      const body = {};
      if (operation === "on") body.on = true;
      if (operation === "off") body.on = false;
      if (operation === "toggle") body.toggle = true;
      if (operation === "color") {
        body.on = true;
        body.color = String(this.getNodeParameter("color", index)).slice(0, 7);
      }
      if (operation === "on" || operation === "brightness" || operation === "color") {
        body.brightness = this.getNodeParameter("brightness", index);
      }
      if (operation === "preset") {
        const field = choice === allLights ? "presetNumber" : "preset";
        body.preset = Number(this.getNodeParameter(field, index));
      }

      // one light that is unplugged must not swallow the rest
      for (const target of targets) {
        const path = `/api/integration/lights/${encodeURIComponent(target)}/state`;

        try {
          const json = operation === "state"
            ? await call(this, "GET", path)
            : await call(this, "POST", path, { body });
          results.push({ json, pairedItem });
        } catch (error) {
          if (choice !== allLights) throw error;
          results.push({ json: { id: target, error: String(error.message || error) }, pairedItem });
        }
      }
    }

    return [results];
  }
}

module.exports = { HomeV4Lights };

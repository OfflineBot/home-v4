const { call } = require("../../shared/home");

const marks = [
  { name: "Normal", value: "normal" },
  { name: "Important", value: "important" },
  { name: "Hidden", value: "hidden" },
];

// Only categories this account may write to: its own and the ones shared
// with it for editing. The timetable is synced and never one of them.
async function listCategories() {
  const data = await call(this, "GET", "/api/integration/calendar/categories");
  return (data.categories || [])
    .filter((category) => category.can_edit)
    .map((category) => ({
      name: category.shared_by ? `${category.name} (from ${category.shared_by})` : category.name,
      value: category.id,
    }));
}

class HomeV4Calendar {
  constructor() {
    this.description = {
      displayName: "Home: Calendar",
      name: "homeV4Calendar",
      icon: "file:calendar.svg",
      group: ["output"],
      version: 1,
      subtitle: '={{$parameter["operation"]}}',
      description: "Add events to your calendar or list its categories",
      defaults: { name: "Calendar" },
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
            { name: "Create Event", value: "create", action: "Create an event" },
            { name: "Get Categories", value: "categories", action: "Get the calendar categories" },
          ],
          default: "create",
        },
        {
          displayName: "Title",
          name: "title",
          type: "string",
          default: "",
          required: true,
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "Start",
          name: "start",
          type: "dateTime",
          default: "",
          required: true,
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "End",
          name: "end",
          type: "dateTime",
          default: "",
          required: true,
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "Categories",
          name: "categories",
          type: "multiOptions",
          typeOptions: { loadOptionsMethod: "listCategories" },
          default: [],
          required: true,
          description: "The event shows in every category picked here, also in shared ones",
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "Room",
          name: "room",
          type: "string",
          default: "",
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "Description",
          name: "description",
          type: "string",
          typeOptions: { rows: 3 },
          default: "",
          displayOptions: { show: { operation: ["create"] } },
        },
        {
          displayName: "Mark",
          name: "mark",
          type: "options",
          options: marks,
          default: "normal",
          displayOptions: { show: { operation: ["create"] } },
        },
      ],
    };

    this.methods = { loadOptions: { listCategories } };
  }

  async execute() {
    const items = this.getInputData();
    const results = [];

    for (let index = 0; index < items.length; index += 1) {
      if (this.getNodeParameter("operation", index) === "categories") {
        const data = await call(this, "GET", "/api/integration/calendar/categories");
        for (const category of data.categories || []) {
          results.push({ json: category, pairedItem: { item: index } });
        }
        continue;
      }

      const body = {
        title: String(this.getNodeParameter("title", index) || ""),
        start: String(this.getNodeParameter("start", index) || ""),
        end: String(this.getNodeParameter("end", index) || ""),
        categories: this.getNodeParameter("categories", index) || [],
        room: String(this.getNodeParameter("room", index) || ""),
        description: String(this.getNodeParameter("description", index) || ""),
        mark: String(this.getNodeParameter("mark", index) || "normal"),
      };

      const event = await call(this, "POST", "/api/integration/calendar/events", { body });
      results.push({ json: event, pairedItem: { item: index } });
    }

    return [results];
  }
}

module.exports = { HomeV4Calendar };

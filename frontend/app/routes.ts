import {
  type RouteConfig,
  index,
  layout,
  route,
} from "@react-router/dev/routes";

export default [
  layout("layouts/auth.tsx", [
    route("login", "routes/login.tsx"),
    route("register", "routes/register.tsx"),
  ]),

  route("login/sso", "routes/login.sso.ts"),
  route("logout", "routes/logout.tsx"),
  route("calendar/api", "routes/calendar.api.ts"),
  route("sync/:job", "routes/sync.job.ts"),
  route("moodle/media/:kind/:id", "routes/moodle.media.ts"),
  route("moodle/:id/zip", "routes/moodle.zip.ts"),
  route("mail/media/:id", "routes/mail.media.ts"),
  route("automation/api", "routes/automation.api.ts"),
  route("automation/icons/*", "routes/automation.icons.ts"),
  route("mail/contacts", "routes/mail.contacts.ts"),
  route("mail/export", "routes/mail.export.ts"),
  route("mail/read", "routes/mail.read.ts"),
  route("machine/status/:id", "routes/machine.status.ts"),
  route("machine/terminal/:id", "routes/machine.terminal.ts"),
  route("lights/api", "routes/lights.api.ts"),
  route("explore", "routes/explore.tsx"),

  layout("layouts/app.tsx", [
    index("routes/home.tsx"),

    route("settings", "routes/settings/layout.tsx", [
      index("routes/settings/index.tsx"),
      route("profile", "routes/settings/profile.tsx"),
      route("connections", "routes/settings/connections.tsx"),
      route("security", "routes/settings/security.tsx"),
      route("sync", "routes/settings/sync.tsx"),
      route("appearance", "routes/settings/appearance.tsx"),
      route("notifications", "routes/settings/notifications.tsx"),
      route("delete", "routes/settings/delete.tsx"),
    ]),

    route("admin", "routes/admin.tsx"),
    route("apps", "routes/apps.tsx"),
    route("calendar", "routes/calendar.tsx"),
    route("grades", "routes/grades.tsx"),
    route("mail", "routes/mail.tsx"),
    route("moodle", "routes/moodle.tsx"),
    route("moodle/:id", "routes/moodle.course.tsx"),
    route("machine", "routes/machine.tsx"),
    route("lights", "routes/lights.tsx"),
    route("automation", "routes/automation.tsx"),
    route("automation/:id", "routes/automation.workflow.tsx"),
    route(":page", "routes/domain.tsx"),
  ]),
] satisfies RouteConfig;

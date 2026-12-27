// What the API accepts for a package task (api/v1alpha1/task_types.go):
// the app name pattern of Task.spec.app and the length of Task.spec.input.
export const NAME = /^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$/;
export const MAX_CHARS = 65536;

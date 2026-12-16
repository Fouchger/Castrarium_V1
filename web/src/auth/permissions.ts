// Mirrors the bits internal/auth/permissions.go assigns -- only the ones a page actually needs
// to decide what to show, not the full set. The real enforcement is always server-side; this is
// only so the UI doesn't show a button that would just come back 403.
export const PermissionAdmin = 1 << 0
export const PermissionManageRequests = 1 << 4
export const PermissionRequest = 1 << 3
export const PermissionRequestMovie = 1 << 5
export const PermissionRequestTV = 1 << 6
export const PermissionManageIssues = 1 << 18
export const PermissionViewIssues = 1 << 19
export const PermissionCreateIssues = 1 << 20

export function hasAnyPermission(granted: number, ...required: number[]): boolean {
  if ((granted & PermissionAdmin) !== 0) {
    return true
  }
  return required.some((p) => (granted & p) !== 0)
}

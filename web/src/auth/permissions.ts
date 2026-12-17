// Mirrors the bits internal/auth/permissions.go assigns -- only the ones a page actually needs
// to decide what to show, not the full set. The real enforcement is always server-side; this is
// only so the UI doesn't show a button that would just come back 403.
export const PermissionAdmin = 1 << 0
export const PermissionManageSettings = 1 << 1
export const PermissionManageUsers = 1 << 2
export const PermissionRequest = 1 << 3
export const PermissionManageRequests = 1 << 4
export const PermissionRequestMovie = 1 << 5
export const PermissionRequestTV = 1 << 6
export const PermissionRequest4K = 1 << 7
export const PermissionRequest4KMovie = 1 << 8
export const PermissionRequest4KTV = 1 << 9
export const PermissionRequestAdvanced = 1 << 10
export const PermissionRequestView = 1 << 11
export const PermissionAutoApprove = 1 << 12
export const PermissionAutoApproveMovie = 1 << 13
export const PermissionAutoApproveTV = 1 << 14
export const PermissionAutoApprove4K = 1 << 15
export const PermissionAutoApprove4KMovie = 1 << 16
export const PermissionAutoApprove4KTV = 1 << 17
export const PermissionManageIssues = 1 << 18
export const PermissionViewIssues = 1 << 19
export const PermissionCreateIssues = 1 << 20
export const PermissionManageBlocklist = 1 << 21
export const PermissionViewBlocklist = 1 << 22
export const PermissionRecentView = 1 << 23
export const PermissionWatchlistView = 1 << 24
export const PermissionManageIndexers = 1 << 25
export const PermissionAutoRequest = 1 << 26
export const PermissionAutoRequestMovie = 1 << 27
export const PermissionAutoRequestTV = 1 << 28

export function hasAnyPermission(granted: number, ...required: number[]): boolean {
  if ((granted & PermissionAdmin) !== 0) {
    return true
  }
  return required.some((p) => (granted & p) !== 0)
}

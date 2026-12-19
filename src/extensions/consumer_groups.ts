export function groupResource(child?: string) {
  if (child === 'consumers') return 'consumer_group_members'
  if (child === 'plugins') return 'consumer_group_plugins'
  return 'consumer_groups'
}

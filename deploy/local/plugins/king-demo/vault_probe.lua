-- Resolve only the synthetic fixture. Never return a value or a provider error.
return {
  schema = kong.db.plugins.schema,
  methods = {
    GET = function(self)
      local prefix = self.params.prefix
      if type(prefix) ~= "string" or not prefix:match("^[a-z][a-z0-9%-]*$") then
        return kong.response.exit(400)
      end
      local vault = kong.db.vaults:select_by_prefix(prefix)
      if not vault or vault.name ~= "env" or vault.config.prefix ~= "KING_T17_" then
        return kong.response.exit(404, { resolved = false })
      end
      local value = kong.vault.get("{vault://" .. prefix .. "/sample}")
      if not value or value == "" then
        return kong.response.exit(404, { resolved = false })
      end
      return kong.response.exit(200, { resolved = true })
    end,
  },
}

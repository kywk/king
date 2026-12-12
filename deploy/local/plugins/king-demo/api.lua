local handler = require "kong.plugins.king-demo.handler"

return {
  ["/king-demo/info"] = {
    schema = kong.db.plugins.schema,
    methods = {
      GET = function()
        return kong.response.exit(200, { name = "king-demo", version = handler.VERSION })
      end,
    },
  },
}

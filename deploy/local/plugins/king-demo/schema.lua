local typedefs = require "kong.db.schema.typedefs"

return {
  name = "king-demo",
  fields = {
    { consumer = typedefs.no_consumer },
    { protocols = typedefs.protocols_http },
    { config = {
        type = "record",
        fields = {
          { message = { type = "string", default = "Hello from King" } },
          { labels = { type = "array", elements = { type = "string" }, default = {} } },
          { token = { type = "string", required = false, encrypted = true, referenceable = true } },
        },
      },
    },
  },
}

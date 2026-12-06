-- luacheck configuration. "min" allows only what every Lua from 5.1 and LuaJIT on provides,
-- so the code keeps running on all of them.
std = "min"
files["spec"] = { std = "+busted" }

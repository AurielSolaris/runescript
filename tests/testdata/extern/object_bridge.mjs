export function inspectObject(value) {
  if (!Object.isFrozen(value) || "secret" in value) throw new Error("unsafe view");
  return value.name;
}
export function roundTrip(value) { return value; }
export function forge() { return {name: "fake"}; }

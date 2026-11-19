import { operationalSafetyRulesResponseSchema } from "@schemas/operational-safety-automation";

const legacyResponse = {
  data: {
    rules: [
      {
        id: "cpu_warning",
        name: "Warning cap",
        enabled: true,
        configured_enabled: true,
        output_id_prefix: "opswarn",
        cooldown: "15m",
        active_khz: 1900000,
        normal_khz: 2100000,
      },
    ],
    override_cap_khz: 0,
  },
};

test("loads an older rule response without guidance fields", () => {
  expect(operationalSafetyRulesResponseSchema.parse(legacyResponse).data.rules[0]?.mitigation).toBe(
    "",
  );
});

test("retains guidance supplied by a newer backend", () => {
  const response = {
    data: {
      ...legacyResponse.data,
      rules: [{ ...legacyResponse.data.rules[0], mitigation: "Check the CPU policy" }],
    },
  };
  expect(operationalSafetyRulesResponseSchema.parse(response).data.rules[0]?.mitigation).toBe(
    "Check the CPU policy",
  );
});

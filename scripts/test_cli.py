#!/usr/bin/env python3
"""Exercise the CLI using generated saves, without distributing game files."""

import argparse
import json
import struct
import subprocess
import tempfile
from pathlib import Path


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--cli", required=True)
    args = parser.parse_args()
    executable = Path(args.cli).resolve()
    prefix = [str(executable)]

    def run(*arguments: str, success: bool = True) -> str:
        result = subprocess.run([*prefix, *map(str, arguments)], text=True, encoding="utf-8", capture_output=True)
        assert (result.returncode == 0) == success, (arguments, result.stdout, result.stderr)
        return result.stdout

    with tempfile.TemporaryDirectory(prefix="xbde-cli-") as directory:
        root = Path(directory)
        original = bytearray(0x153860)
        struct.pack_into("<I", original, 0, 7)
        struct.pack_into("<H", original, 0x152318, 1)
        struct.pack_into("<H", original, 0x15231A, 2)
        original[0x152330] = 2
        struct.pack_into("<I", original, 0x152368, 20)
        struct.pack_into("<I", original, 0x1524A0, 20)
        original[0x1536E8] = 1
        original[0x1536E8 + 22] = 3
        original[0x1536E8 + 20] = 1
        source = root / "bfsgame00.sav"
        output = root / "output.sav"
        source.write_bytes(original)
        format10 = root / "format10.sav"
        shifted = bytearray(0x153F30)
        shifted[:0x152318] = original[:0x152318]
        shifted[0x1526D8:0x153C20] = original[0x152318:]
        struct.pack_into("<I", shifted, 0, 10)
        format10.write_bytes(shifted)
        info = json.loads(run("inspect", format10))
        assert (info["FormatVersion"], info["Size"], info["PartyIds"]) == (10, len(shifted), [1, 2])
        run("character", format10, format10, "1", "--ap", "4321")
        struct.pack_into("<I", shifted, 0x152728 + 8, 4321)
        assert format10.read_bytes() == shifted
        assert "collectopaedia" in run("--help")
        plan = json.loads(run("collectopaedia-plan", source))
        assert plan["PreviewOnly"] and plan["NewEntryCount"] == 300 and len(plan["Rewards"]) == 123
        plan = json.loads(run("collectopaedia-plan", source, "--page", "2"))
        assert [reward["Id"] for reward in plan["Rewards"]] == [2, 3, 4, 5, 6, 7, 1]
        assert plan["Rewards"][0]["EffectId"] == 77 and plan["Rewards"][0]["FixedStrength"] == 10
        assert json.loads(run("collectopaedia-plan", source, "--entry", "1"))["Rewards"] == []
        run("collectopaedia-plan", source, "--page", "29", success=False)
        run("collectopaedia-plan", source, "--entry", "301", success=False)
        run("collectopaedia-plan", source, "--entry", "0", success=False)
        run("collectopaedia-plan", source, "--unknown", success=False)
        assert source.read_bytes() == original and not output.exists()
        run("complete-collectopaedia", source, output, "--page", "2")
        completed = output.read_bytes()
        assert source.read_bytes() == original
        info = json.loads(run("collectopaedia", output))
        page = next(page for page in info["Pages"] if page["MapId"] == 2)
        assert page["RegisteredCount"] == page["Count"] and info["RegisteredCount"] == page["Count"]
        assert json.loads(run("collectopaedia-plan", output, "--page", "2"))["Rewards"] == []
        run("complete-collectopaedia", output, output, "--page", "2")
        assert output.read_bytes() == completed
        run("complete-collectopaedia", source, output, "--entry", "301", success=False)
        assert output.read_bytes() == completed and source.read_bytes() == original
        full_source = root / "full-collection.sav"
        full_bytes = bytearray(original)
        for index in range(500):
            full_bytes[0x2C380 + index * 0x2C + 0x10] = 2
        full_source.write_bytes(full_bytes)
        run("complete-collectopaedia", full_source, output, success=False)
        assert output.read_bytes() == completed and full_source.read_bytes() == full_bytes
        output.unlink()
        collection_source = root / "collection.sav"
        for future in (False, True):
            collection_bytes = bytearray(original)
            if future:
                struct.pack_into("<H", collection_bytes, 0x15231A, 14)
                struct.pack_into("<I", collection_bytes, 0x152368 + 13 * 0x138, 20)
            ids = (319, 346) if future else (1, 32, 300)
            for item_id in ids:
                bit = 0x19E9 + item_id
                collection_bytes[0x148D6C + (bit >> 3)] |= 1 << (bit & 7)
            # Adjacent placeholders and the other campaign must not appear.
            for item_id in (301, 318, 347, 349, 1 if future else 319):
                bit = 0x19E9 + item_id
                collection_bytes[0x148D6C + (bit >> 3)] |= 1 << (bit & 7)
            collection_source.write_bytes(collection_bytes)
            info = json.loads(run("collectopaedia", collection_source))
            assert info["Supported"] and info["Count"] == (28 if future else 300)
            assert info["RegisteredCount"] == len(ids) and len(info["Pages"]) == (2 if future else 21)
            entries = [entry for page in info["Pages"] for entry in page["Entries"]]
            assert {entry["Id"] for entry in entries if entry["IsRegistered"]} == set(ids)
            assert entries[0]["ItemId"] == (3956 if future else 1852)
            plan = json.loads(run("collectopaedia-plan", collection_source))
            assert plan["NewEntryCount"] == (28 if future else 300) - len(ids)
            run("collectopaedia-plan", collection_source, "--entry", "1" if future else "319", success=False)
            assert collection_source.read_bytes() == collection_bytes and not output.exists()
            run("complete-collectopaedia", collection_source, output)
            completed_info = json.loads(run("collectopaedia", output))
            assert completed_info["Count"] == completed_info["RegisteredCount"] == (28 if future else 300)
            reward_plan = json.loads(run("collectopaedia-plan", output))
            assert reward_plan["Rewards"] == [] and reward_plan["NewAchievementIds"] == []
            completed_bytes = output.read_bytes()
            run("complete-collectopaedia", output, output)
            assert output.read_bytes() == completed_bytes and collection_source.read_bytes() == collection_bytes
            output.unlink()
            for unsupported in ("version", "campaign"):
                unknown = bytearray(collection_bytes)
                if unsupported == "version":
                    struct.pack_into("<I", unknown, 0, 8)
                else:
                    unknown[0x152330] = 1
                collection_source.write_bytes(unknown)
                info = json.loads(run("collectopaedia", collection_source))
                assert not info["Supported"] and info["Count"] == 0 and info["Pages"] == []
                run("collectopaedia-plan", collection_source, success=False)
                run("complete-collectopaedia", collection_source, output, success=False)
                assert not output.exists()
                assert collection_source.read_bytes() == unknown
        assert "max-colony6" in run("--help")
        colony_bytes = bytearray(original)
        colony_bytes[0xCF8:0xCFF] = bytes([20, 30, 1, 0, 0, 0, 0])
        colony_source = root / "colony6.sav"
        colony_source.write_bytes(colony_bytes)
        info = json.loads(run("colony6", colony_source))
        assert info["CanMaximize"] and info["Housing"] == 1 and info["Development"] == 20
        rows = [
            (2,4,0,51,991), (2,8,0,52,992), (3,15,0,53,993), (3,18,0,54,994), (3,27,46,55,995),
            (2,1,0,0,0), (2,1,0,96,0), (2,1,0,0,0), (3,1,0,0,0), (4,2,0,0,982),
            (1,0,0,0,984), (2,0,38,0,985), (2,0,0,0,986), (3,0,0,0,987), (5,3,0,0,998),
            (3,0,0,0,934), (3,2,39,0,990), (4,0,53,0,997), (5,0,44,0,937), (6,3,29,0,938),
            (0,0,32,0,0), (0,0,33,0,0), (0,0,34,0,0), (0,0,35,0,0), (0,0,36,0,0),
        ]
        expected = bytearray(colony_bytes)
        for category in range(5):
            for level in range(colony_bytes[0xCFA + category], 5):
                development, population, effect, self_flag, quest = rows[category * 5 + level]
                expected[0xCF8] += development
                expected[0xCF9] += population
                if effect:
                    bit = 0x278A + effect - 0xA20
                    expected[0x50 + (bit >> 3)] |= 1 << (bit & 7)
                if self_flag:
                    expected[0xC94 + self_flag] = 1
                if quest:
                    expected[0x5F0 + quest] = 200
            expected[0xCFA + category] = 5
        run("max-colony6", colony_source, output)
        assert output.read_bytes() == expected and colony_source.read_bytes() == colony_bytes
        assert json.loads(run("colony6", output))["IsMaximum"]
        run("max-colony6", output, output)
        assert output.read_bytes() == expected
        for offset, value in [(0, 8), (0xCF8, 255), (0xCF9, 255), (0xCFA, 6),
                              (0xCFE, 1), (0xCF4, 2), (0x5F0 + 998, 255)]:
            invalid_colony = bytearray(colony_bytes)
            invalid_colony[offset] = value
            colony_source.write_bytes(invalid_colony)
            assert not json.loads(run("colony6", colony_source))["CanMaximize"]
            run("max-colony6", colony_source, output, success=False)
            assert output.read_bytes() == expected and colony_source.read_bytes() == invalid_colony
        for kind in ["unstarted", "future", "unknown"]:
            invalid_colony = bytearray(colony_bytes)
            if kind == "unstarted":
                invalid_colony[0xCFA:0xCFF] = bytes(5)
            elif kind == "future":
                struct.pack_into("<H", invalid_colony, 0x15231A, 14)
                struct.pack_into("<I", invalid_colony, 0x152368 + 13 * 0x138, 20)
            else:
                invalid_colony[0x152330] = 1
            colony_source.write_bytes(invalid_colony)
            info = json.loads(run("colony6", colony_source))
            assert info is None or not info["CanMaximize"]
            run("max-colony6", colony_source, output, success=False)
            assert output.read_bytes() == expected
        equipment_bytes = bytearray(original)
        slots = ["Weapon", "Head", "Torso", "Arms", "Legs", "Feet"]
        starts = [0x3B10, 0x98D0, 0xF690, 0x15450, 0x1B210, 0x20FD0]
        for character in range(1, 16):
            for slot in range(6):
                field = 0x28 if slot == 0 else 0x10 + slot * 4
                struct.pack_into("<I", equipment_bytes, 0x152368 + (character - 1) * 0x138 + field, 0xFFFF)
        equipment_source = root / "equipment-inventory.sav"
        equipment_source.write_bytes(equipment_bytes)
        assert "fill-missing-equipment" in run("--help")
        for slot_index, slot in enumerate(slots):
            info = json.loads(run("equipment-inventory", equipment_source, slot))
            assert info["Supported"] and info["Capacity"] == 500 and info["Count"] == 0
            assert info["Items"] == [] and info["Catalog"]
            definition = info["Catalog"][0]
            run("add-equipment", equipment_source, output, definition["Id"])
            expected = bytearray(equipment_bytes)
            start = starts[slot_index]
            item_type = 2 if slot_index == 0 else slot_index + 3
            struct.pack_into("<HHHHH", expected, start, 0, item_type, definition["Id"], item_type, 1)
            struct.pack_into("<I", expected, start + 0xC, 1)
            expected[start + 0x10] = 1
            expected[start + 0x14] = definition["ArmorClass"]
            expected[start + 0x15] = definition["GemSlotCount"]
            for socket in range(1, 4):
                fixed = definition[f"FixedGem{socket}"]
                if fixed:
                    struct.pack_into("<I", expected, start + 0x1C + (socket - 1) * 8, fixed | (1 << 16))
            struct.pack_into("<I", expected, 0x46900 + item_type * 4, 1)
            assert output.read_bytes() == expected
            row = json.loads(run("equipment-inventory", output, slot))["Items"][0]
            assert row["IsValid"] and row["CanDelete"] and row["EquippedBy"] == []
            run("equipment-favorite", output, output, slot, "0", "true")
            expected[start + 0x11] = 1
            assert output.read_bytes() == expected
            run("equipment-favorite", output, output, slot, "0", "yes", success=False)
            assert output.read_bytes() == expected
            run("delete-equipment", output, output, slot, "0")
            expected[start + 0x10] = 0
            assert output.read_bytes() == expected
        run("fill-missing-equipment", equipment_source, output, "Weapon", "2")
        filled = output.read_bytes()
        info = json.loads(run("equipment-inventory", output, "Weapon"))
        targets = [row for row in info["Catalog"] if 2 in row["Characters"]]
        assert {row["ItemId"] for row in info["Items"]} == {row["Id"] for row in targets}
        assert len(info["Items"]) == len(targets) > 5
        assert all(before == after or 0x3B10 <= index < 0x98D0 or 0x46908 <= index < 0x4690C
                   for index, (before, after) in enumerate(zip(equipment_bytes, filled)))
        run("fill-missing-equipment", output, output, "Weapon", "2")
        assert output.read_bytes() == filled
        for command in [("add-equipment", "5"), ("fill-missing-equipment", "Weapon", "14"),
                        ("delete-equipment", "Weapon", "500"), ("equipment-favorite", "bad", "0", "false")]:
            run(command[0], equipment_source, output, *command[1:], success=False)
            assert output.read_bytes() == filled
        full_equipment = bytearray(equipment_bytes)
        for index in range(499):
            full_equipment[0x3B10 + index * 0x30 + 0x10] = 2
        equipment_source.write_bytes(full_equipment)
        run("fill-missing-equipment", equipment_source, output, "Weapon", "2", success=False)
        assert output.read_bytes() == filled and equipment_source.read_bytes() == full_equipment
        equipment_source.write_bytes(equipment_bytes)
        assert "region-affinities" in run("--help")
        regions = json.loads(run("region-affinities", source))
        assert regions["Supported"] and regions["MaximumPoints"] == 10000 and regions["FiveStarPoints"] == 8000
        assert [row["Id"] for row in regions["Regions"]] == [1, 2, 3, 4, 5]
        assert all(row["Points"] == 0 and row["Stars"] == 1 for row in regions["Regions"])
        run("region-affinity", source, output, "3", "--stars", "5")
        region_edit = bytearray(original)
        struct.pack_into("<H", region_edit, 0xDF8, 8000)
        assert output.read_bytes() == region_edit
        run("region-affinity", output, output, "3", "--points", "9999")
        struct.pack_into("<H", region_edit, 0xDF8, 9999)
        run("region-affinity", output, output, "3", "--stars", "5")
        assert output.read_bytes() == region_edit
        for region_id, option, value in [("0", "--points", "1"), ("6", "--points", "1"),
                                         ("1", "--points", "10001"), ("1", "--points", "-1"),
                                         ("1", "--stars", "0"), ("1", "--stars", "6"),
                                         ("1", "--stars", "1.5"), ("1", "--level", "5")]:
            run("region-affinity", source, output, region_id, option, value, success=False)
            assert output.read_bytes() == region_edit
        run("region-affinity", source, output, "1", "--points", "1", "--stars", "5", success=False)
        assert output.read_bytes() == region_edit
        run("max-region-affinity", source, output, "5")
        region_edit = bytearray(original)
        struct.pack_into("<H", region_edit, 0xDFC, 10000)
        assert output.read_bytes() == region_edit
        run("max-all-region-affinity", source, output)
        for region_id in range(1, 6):
            struct.pack_into("<H", region_edit, 0xDF2 + 2 * region_id, 10000)
        assert output.read_bytes() == region_edit
        run("max-all-region-affinity", output, output)
        assert output.read_bytes() == region_edit and source.read_bytes() == original
        for kind in ("version", "future", "unknown"):
            protected = bytearray(original)
            if kind == "version":
                struct.pack_into("<I", protected, 0, 8)
            elif kind == "future":
                struct.pack_into("<H", protected, 0x15231A, 14)
                struct.pack_into("<I", protected, 0x152368 + 13 * 0x138, 20)
            else:
                protected[0x152330] = 1
            protected_path = root / f"region-{kind}.sav"
            protected_path.write_bytes(protected)
            assert not json.loads(run("region-affinities", protected_path))["Supported"]
            run("max-all-region-affinity", protected_path, output, success=False)
            run("region-affinity", protected_path, output, "1", "--stars", "5", success=False)
            assert output.read_bytes() == region_edit and protected_path.read_bytes() == protected
        achievements = json.loads(run("achievements", source))
        assert achievements["Supported"] and achievements["Total"] == 200 and achievements["Completed"] == 0
        run("unlock-achievement", source, output, "200")
        single = output.read_bytes()
        assert single[0x557] == 1
        assert struct.unpack_from("<H", single, 0xE30)[0] == 100
        run("unlock-achievement", source, output, "201", success=False)
        assert output.read_bytes() == single
        run("unlock-all-achievements", source, output)
        full = output.read_bytes()
        assert json.loads(run("achievements", output))["Completed"] == 200
        assert full[0x557:0x570] == bytes([255]) * 25
        assert all(before == after or 0x557 <= index < 0x570 or 0xE30 <= index < 0xFC0
                   for index, (before, after) in enumerate(zip(original, full)))
        run("unlock-all-achievements", output, output)
        assert output.read_bytes() == full and source.read_bytes() == original
        inconsistent = bytearray(original)
        inconsistent[0x557] = 128
        struct.pack_into("<H", inconsistent, 0xE3E, 4256)
        inconsistent_path = root / "unmet-counter.sav"
        inconsistent_path.write_bytes(inconsistent)
        item = json.loads(run("achievements", inconsistent_path))["Items"][6]
        assert item["Progress"] == 4256 and item["Completed"] and item["HasUnmetCompletedCounter"]
        assert item["CounterMeetsRequirement"] is False and not item["CanUnlock"]
        run("unlock-achievement", inconsistent_path, output, "7")
        assert output.read_bytes() == inconsistent and inconsistent_path.read_bytes() == inconsistent
        assert item["CanRepairCounter"]
        run("repair-achievement-counter", inconsistent_path, output, "7")
        repaired = bytearray(inconsistent)
        struct.pack_into("<H", repaired, 0xE3E, 5000)
        assert output.read_bytes() == repaired and inconsistent_path.read_bytes() == inconsistent
        run("repair-achievement-counter", output, output, "7")
        assert output.read_bytes() == repaired
        run("repair-achievement-counter", inconsistent_path, output, "201", success=False)
        assert output.read_bytes() == repaired
        run("repair-achievement-counter", source, output, "7")
        assert output.read_bytes() == original
        mixed = bytearray(inconsistent)
        for achievement_id, points in [(31, 435), (92, 805), (129, 320), (4, 65000)]:
            bit = 0x2838 + achievement_id % 200
            mixed[0x50 + (bit >> 3)] |= 1 << (bit & 7)
            struct.pack_into("<H", mixed, 0xE30 + achievement_id % 200 * 2, points)
        mixed_path = root / "mixed-counters.sav"
        mixed_path.write_bytes(mixed)
        run("repair-all-achievement-counters", mixed_path, output)
        mixed_expected = bytearray(mixed)
        for achievement_id, points in [(7, 5000), (31, 1000), (92, 2000), (129, 366)]:
            struct.pack_into("<H", mixed_expected, 0xE30 + achievement_id * 2, points)
        assert output.read_bytes() == mixed_expected and mixed_path.read_bytes() == mixed
        run("repair-all-achievement-counters", output, output)
        assert output.read_bytes() == mixed_expected
        assert json.loads(run("achievements", output))["Completed"] == 5
        for kind in ("version", "future", "unknown"):
            protected_path = root / f"region-{kind}.sav"
            run("repair-achievement-counter", protected_path, output, "7", success=False)
            run("repair-all-achievement-counters", protected_path, output, success=False)
            assert output.read_bytes() == mixed_expected
        assert run("--version").strip()
        assert json.loads(run("inspect", source))["PartyIds"] == [1, 2]
        affinity = json.loads(run("affinities", source))
        assert affinity["Supported"] and affinity["MaximumPoints"] == 5000 and len(affinity["Pairs"]) == 1
        assert affinity["Pairs"][0]["Index"] == 1 and affinity["Pairs"][0]["Points"] == 0
        run("affinity", source, output, "2", "1", "--points", "2000")
        pair_edit = bytearray(original)
        struct.pack_into("<H", pair_edit, 0xE02, 2000)
        struct.pack_into("<I", pair_edit, 0x152410, 2)
        struct.pack_into("<I", pair_edit, 0x152544, 2)
        assert output.read_bytes() == pair_edit
        for first, second, points in [(1, 1, 5), (3, 8, 5), (1, 14, 5), (1, 2, 5001), (1, 2, -1)]:
            run("affinity", source, output, first, second, "--points", points, success=False)
            assert output.read_bytes() == pair_edit
        run("max-affinity", source, output, "1", "2")
        struct.pack_into("<H", pair_edit, 0xE02, 5000)
        struct.pack_into("<I", pair_edit, 0x152410, 4)
        struct.pack_into("<I", pair_edit, 0x152544, 4)
        assert output.read_bytes() == pair_edit
        run("affinity", output, output, "1", "2", "--points", "0")
        struct.pack_into("<H", pair_edit, 0xE02, 0)
        assert output.read_bytes() == pair_edit
        run("max-all-affinity", output, output)
        struct.pack_into("<H", pair_edit, 0xE02, 5000)
        assert output.read_bytes() == pair_edit and source.read_bytes() == original
        run("copy", source, output)
        assert output.read_bytes() == original
        run("resources", source, output, "--money", "123", "--noponstones", "456")
        changed = output.read_bytes()
        assert struct.unpack_from("<I", changed, 0x151B40)[0] == 123
        assert struct.unpack_from("<I", changed, 0x10)[0] == 456
        for index, (before, after) in enumerate(zip(original, changed)):
            assert before == after or 0x10 <= index < 0x14 or 0x151B40 <= index < 0x151B44
        for amount in ("0", "999999999"):
            run("resources", source, output, "--money", amount, "--noponstones", amount)
            resource_bytes = output.read_bytes()
            assert struct.unpack_from("<I", resource_bytes, 0x151B40)[0] == int(amount)
            assert struct.unpack_from("<I", resource_bytes, 0x10)[0] == int(amount)
        prior_output = output.read_bytes()
        for option in ("--money", "--noponstones"):
            for invalid in ("1000000000", "4294967295", "-1", "1.5"):
                run("resources", source, output, option, invalid, success=False)
                assert output.read_bytes() == prior_output and source.read_bytes() == original
        high_resources = bytearray(original)
        struct.pack_into("<I", high_resources, 0x151B40, 0xFFFFFFFF)
        struct.pack_into("<I", high_resources, 0x10, 0xFFFFFFFF)
        high_resource_path = root / "high-resources.sav"
        high_resource_path.write_bytes(high_resources)
        run("resources", high_resource_path, output, "--money", "123")
        expected_resources = bytearray(high_resources)
        struct.pack_into("<I", expected_resources, 0x151B40, 123)
        assert output.read_bytes() == expected_resources
        run("resources", high_resource_path, output, "--noponstones", "456")
        expected_resources = bytearray(high_resources)
        struct.pack_into("<I", expected_resources, 0x10, 456)
        assert output.read_bytes() == expected_resources
        run("resources", high_resource_path, output, "--money", "123", "--noponstones", "1000000000", success=False)
        assert output.read_bytes() == expected_resources and high_resource_path.read_bytes() == high_resources
        run("character", source, output, "1", "--ap", "321", "--coins", "999")
        character_bytes = output.read_bytes()
        assert struct.unpack_from("<II", character_bytes, 0x152370) == (321, 999)
        assert character_bytes[:0x152370] == original[:0x152370]
        assert character_bytes[0x152378:] == original[0x152378:]
        run("character", source, output, "1", "--reserve-exp", "199999998")
        reserve_bytes = output.read_bytes()
        assert struct.unpack_from("<I", reserve_bytes, 0x15245C)[0] == 199999998
        assert reserve_bytes[:0x15245C] == original[:0x15245C]
        assert reserve_bytes[0x152460:] == original[0x152460:]
        run("progression", source, output, "1", "--level", "1", "--exp", "101")
        progression = output.read_bytes()
        assert struct.unpack_from("<II", progression, 0x152368) == (3, 1)
        assert struct.unpack_from("<II", progression, 0x152454) == (3, 0)
        for index, (before, after) in enumerate(zip(original, progression)):
            assert before == after or 0x152368 <= index < 0x152370 or 0x152454 <= index < 0x15245c
        for field, invalid_value in (("--level", "0"), ("--level", "100"), ("--exp", "100000000"), ("--exp", "1.5")):
            run("progression", source, output, "1", field, invalid_value, success=False)
            assert output.read_bytes() == progression
        output.write_bytes(reserve_bytes)
        for field, invalid_value in (("--ap", "100000000"), ("--reserve-exp", "199999999")):
            run("character", source, output, "1", field, invalid_value, success=False)
            assert output.read_bytes() == reserve_bytes
        run("character", source, output, "1", "--ap", "1", "--reserve-exp", "199999999", success=False)
        assert output.read_bytes() == reserve_bytes
        run("max-ap", source, output)
        bulk = output.read_bytes()
        for record in (0x152368, 0x1524A0):
            assert struct.unpack_from("<I", bulk, record + 8)[0] == 99999999
        for index, (before, after) in enumerate(zip(original, bulk)):
            assert before == after or 0x152370 <= index < 0x152374 or 0x1524A8 <= index < 0x1524AC
        output.write_bytes(character_bytes)
        run("character", source, output, "1", "--ap", "1", "--coins", "1000", success=False)
        assert output.read_bytes() == character_bytes
        run("character", source, output, "14", "--ap", "1", success=False)
        run("character", source, output, "1", "--ap", "-1", success=False)
        output.write_bytes(changed)
        for invalid in ("-1", "1.5", "4294967296", "wrong"):
            run("resources", source, output, "--money", invalid, success=False)
            assert output.read_bytes() == changed
        run("resources", source, output, "--money", "1", "--money", "2", success=False)
        run("resources", source, output, "--unknown", "1", success=False)
        run("copy", source, source, success=False)
        invalid = root / "invalid.sav"
        invalid.write_bytes(b"invalid")
        run("inspect", invalid, success=False)
        assert source.read_bytes() == original
        assert not list(root.glob(".xbde-*.tmp"))
        arts = json.loads(run("arts", source, "1"))
        slash = next(art for art in arts if art["Id"] == 12)
        assert slash["Level"] == 3 and slash["MaximumLevel"] == 12
        run("art", source, output, "1", "12", "--level", "8")
        art_bytes = output.read_bytes()
        assert art_bytes[0x1536E8 + 22:0x1536E8 + 24] == bytes((8, 3))
        assert art_bytes[:0x1536E8 + 22] == original[:0x1536E8 + 22]
        assert art_bytes[0x1536E8 + 24:] == original[0x1536E8 + 24:]
        for invalid in ("0", "13", "1.5", "-1", "4294967295", "4294967296"):
            run("art", source, output, "1", "12", "--level", invalid, success=False)
            assert output.read_bytes() == art_bytes
        for art_id in ("1", "17", "20", "189", "invalid"):
            run("max-art", source, output, "1", art_id, success=False)
            assert output.read_bytes() == art_bytes
        run("max-art", source, output, "1", "12")
        assert output.read_bytes()[0x1536E8 + 22:0x1536E8 + 24] == bytes((12, 7))
        run("max-arts", source, output, "1")
        bulk_arts = output.read_bytes()
        assert bulk_arts[0x1536E8 + 20:0x1536E8 + 24] == bytes((12, 7, 12, 7))
        assert bulk_arts[:0x1536E8 + 20] == original[:0x1536E8 + 20]
        assert bulk_arts[0x1536E8 + 24:] == original[0x1536E8 + 24:]
        assert source.read_bytes() == original

        battle_soul = next(art for art in arts if art["Id"] == 17)
        assert battle_soul["CanLearn"] and battle_soul["IsLevelLearned"] and battle_soul["LearnLevel"] > 0
        assert not next(art for art in arts if art["Id"] == 5)["CanLearn"]
        assert next(art for art in arts if art["Id"] == 5)["RequiresEvent"]
        assert "learn-max-all-arts" in run("--help")
        run("learn-art", source, output, "1", "17")
        learned = output.read_bytes()
        expected = bytearray(original)
        expected[0x1536E8 + 32] = 1
        assert learned == expected
        for art_id in ("1", "5", "20", "189"):
            run("learn-art", source, output, "1", art_id, success=False)
            assert output.read_bytes() == learned
        run("learn-art", output, output, "1", "17", success=False)
        assert output.read_bytes() == learned
        run("learn-max-arts", source, output, "1")
        learned_max = json.loads(run("arts", output, "1"))
        assert all(art["Level"] == art["MaximumLevel"] for art in learned_max if art["IsLevelLearned"])
        assert all(not art["Learned"] for art in learned_max if art["RequiresEvent"])
        assert output.read_bytes()[:0x1536E8] == original[:0x1536E8]
        assert json.loads(run("arts", output, "2")) == json.loads(run("arts", source, "2"))
        run("learn-max-all-arts", source, output)
        all_learned = output.read_bytes()
        for character_id in ("1", "2"):
            assert all(art["Level"] == art["MaximumLevel"] for art in json.loads(run("arts", output, character_id))
                       if art["IsLevelLearned"])
        run("learn-max-all-arts", output, output)
        assert output.read_bytes() == all_learned and source.read_bytes() == original

        event_source = root / "event-arts.sav"
        event_original = bytearray(original)
        struct.pack_into("<HH", event_original, 0x15231C, 7, 8)
        event_original[0x152330] = 4
        for owner in (7, 8):
            struct.pack_into("<I", event_original, 0x152368 + (owner - 1) * 0x138, 99)
        for art_id in (118, 143):
            event_original[0x1536E8 + (art_id - 1) * 2 + 1] = 0x80
        event_source.write_bytes(event_original)
        for owner, art_id in ((7, 118), (8, 143)):
            event_art = next(art for art in json.loads(run("arts", event_source, str(owner))) if art["Id"] == art_id)
            assert event_art["CanLearn"] and event_art["RequiresEvent"] and not event_art["IsLevelLearned"]
            run("learn-art", event_source, output, str(owner), str(art_id))
            event_expected = bytearray(event_original)
            event_expected[0x1536E8 + (art_id - 1) * 2] = 1
            assert output.read_bytes() == event_expected
            run("learn-art", output, output, str(owner), str(art_id), success=False)
            assert output.read_bytes() == event_expected
            run("learn-max-arts", event_source, output, str(owner))
            assert output.read_bytes()[0x1536E8 + (art_id - 1) * 2:0x1536E8 + art_id * 2] == bytes((12, 0x87))
            assert output.read_bytes()[:0x1536E8] == event_original[:0x1536E8]
        run("learn-max-all-arts", event_source, output)
        event_all = output.read_bytes()
        assert all(event_all[0x1536E8 + (art_id - 1) * 2:0x1536E8 + art_id * 2] == bytes((12, 0x87))
                   for art_id in (118, 143))
        run("learn-max-all-arts", output, output)
        assert output.read_bytes() == event_all and event_source.read_bytes() == event_original
        protected_event = root / "protected-event-arts.sav"
        for future, version in ((False, 8), (True, 7)):
            protected_bytes = bytearray(event_original)
            struct.pack_into("<I", protected_bytes, 0, version)
            if future:
                struct.pack_into("<H", protected_bytes, 0x15231E, 14)
                struct.pack_into("<I", protected_bytes, 0x152368 + 13 * 0x138, 99)
            protected_event.write_bytes(protected_bytes)
            run("learn-art", protected_event, output, "7", "118", success=False)
            assert output.read_bytes() == event_all and protected_event.read_bytes() == protected_bytes

        links_original = bytearray(original)
        struct.pack_into("<H", links_original, 0xDF0, 390)
        for record in (0x152368, 0x1524A0):
            struct.pack_into("<I", links_original, record + 0xC, 999)
            struct.pack_into("<5I", links_original, record + 0x90, 5, 5, 5, 5, 5)
            struct.pack_into("<8I", links_original, record + 0xA4, *([4] * 8))
        links_source = root / "links.sav"
        links_source.write_bytes(links_original)
        links = json.loads(run("skill-links", links_source, "1"))
        assert links["Supported"] and links["AffinityCoins"] == 999 and links["LinkedSkillCoinCost"] == 0
        assert len(links["Slots"]) == 5 and all(slot["SourceCharacterId"] == 2 for slot in links["Slots"])
        first = links["Slots"][0]
        assert first["Shape"] == "Square" and first["HighestUnlockedSlot"] == 4
        chosen = first["Choices"][0]
        assert chosen["Shape"] == 1 and chosen["CharacterId"] == 2
        run("skill-link", links_source, output, "1", "2", "1", str(chosen["Id"]))
        expected_links = bytearray(links_original)
        expected_links[0x152368 + 0xC4 + 5] = chosen["Id"]
        assert output.read_bytes() == expected_links
        for source_id, slot, skill_id in (("1", "1", "1"), ("2", "0", "none"), ("2", "6", "none"),
                                          ("3", "1", "51"), ("2", "1", "201"), ("2", "1", "1")):
            run("skill-link", links_source, output, "1", source_id, slot, skill_id, success=False)
            assert output.read_bytes() == expected_links
        run("skill-link", output, output, "1", "2", "1", "none")
        assert output.read_bytes() == links_original and links_source.read_bytes() == links_original
        zero_coins = bytearray(links_original)
        struct.pack_into("<I", zero_coins, 0x152368 + 0xC, 0)
        poor_links = root / "poor-links.sav"
        poor_links.write_bytes(zero_coins)
        run("skill-link", poor_links, output, "1", "2", "1", str(chosen["Id"]), success=False)
        assert output.read_bytes() == links_original

        skills_original = bytearray(original)
        for character_id in (1, 2):
            record = 0x152368 + (character_id - 1) * 0x138
            struct.pack_into("<5I", skills_original, record + 0x7C, 123, 234, 45, 56, 67)
            struct.pack_into("<5I", skills_original, record + 0x90, 1, 0, 0, 0, 0)
        for flag in (1, 4):  # Shulk's fourth tree and Reyn's fifth tree.
            bit = 0x2CDD + flag
            skills_original[0x50 + (bit >> 3)] |= 1 << (bit & 7)
        skills_source = root / "skills.sav"
        skills_source.write_bytes(skills_original)
        skills = json.loads(run("skills", skills_source, "1"))
        assert [tree["Index"] for tree in skills] == [1, 2, 3, 4, 5]
        assert [tree["IsUnlocked"] for tree in skills] == [True, True, True, True, False]
        assert [tree["CanEdit"] for tree in skills] == [True, True, True, True, False]
        assert [tree["LearnedCount"] for tree in skills] == [1, 0, 0, 0, 0]
        assert [tree["Progress"] for tree in skills] == [123, 234, 45, 56, 67]
        assert [tree["MaximumProgress"] for tree in skills] == [699, 299, 299, 199, 199]
        assert [skill["RequiredSP"] for skill in skills[0]["Skills"]] == [0, 700, 1000, 2000, 3500]
        for count in (0, 3, 5):
            run("skill-tree", skills_source, output, "1", "2", "--learned", count)
            expected = bytearray(skills_original)
            struct.pack_into("<I", expected, 0x152368 + 0x80, 0)
            struct.pack_into("<I", expected, 0x152368 + 0x94, count)
            assert output.read_bytes() == expected
        for progress in (0, 299):
            run("skill-tree", skills_source, output, "1", "2", "--sp", progress)
            expected = bytearray(skills_original)
            struct.pack_into("<I", expected, 0x152368 + 0x80, progress)
            assert output.read_bytes() == expected
        skill_bytes = output.read_bytes()
        for field, invalid_value in (("--learned", "6"), ("--learned", "1.5"),
                                     ("--sp", "300"), ("--sp", "1.5"),
                                     ("--sp", "-1"), ("--sp", "4294967296")):
            run("skill-tree", skills_source, output, "1", "2", field, invalid_value, success=False)
            assert output.read_bytes() == skill_bytes
        run("skill-tree", skills_source, output, "1", "1", "--learned", "0", success=False)
        assert output.read_bytes() == skill_bytes
        for arguments in (("skill-tree", "--learned", "5"), ("skill-tree", "--sp", "0"),
                          ("max-skill-tree",)):
            run(arguments[0], skills_source, output, "1", "5", *arguments[1:], success=False)
            assert output.read_bytes() == skill_bytes
        for tree_index in ("0", "6"):
            run("max-skill-tree", skills_source, output, "1", tree_index, success=False)
            assert output.read_bytes() == skill_bytes
        run("max-skill-tree", skills_source, output, "1", "4")
        expected = bytearray(skills_original)
        struct.pack_into("<I", expected, 0x152368 + 0x88, 0)
        struct.pack_into("<I", expected, 0x152368 + 0x9C, 5)
        assert output.read_bytes() == expected
        completed_source = root / "completed-skills.sav"
        completed_source.write_bytes(expected)
        skill_bytes = output.read_bytes()
        run("skill-tree", completed_source, output, "1", "4", "--sp", "0", success=False)
        assert output.read_bytes() == skill_bytes
        run("max-skills", skills_source, output, "1")
        expected = bytearray(skills_original)
        for tree_index in (1, 2, 3, 4):
            struct.pack_into("<I", expected, 0x152368 + 0x7C + (tree_index - 1) * 4, 0)
            struct.pack_into("<I", expected, 0x152368 + 0x90 + (tree_index - 1) * 4, 5)
        assert output.read_bytes() == expected
        run("max-all-skills", skills_source, output)
        for tree_index in (1, 2, 3, 5):
            struct.pack_into("<I", expected, 0x1524A0 + 0x7C + (tree_index - 1) * 4, 0)
            struct.pack_into("<I", expected, 0x1524A0 + 0x90 + (tree_index - 1) * 4, 5)
        assert output.read_bytes() == expected
        skill_bytes = output.read_bytes()
        run("max-all-skills", output, output)
        assert output.read_bytes() == skill_bytes
        assert skills_source.read_bytes() == skills_original

        assert "unlock-max-all-skills" in run("--help")
        run("unlock-skill-tree", skills_source, output, "1", "5")
        expected = bytearray(skills_original)
        bit = 0x2CDD + 2
        expected[0x50 + (bit >> 3)] |= 1 << (bit & 7)
        assert output.read_bytes() == expected
        run("unlock-skill-tree", output, output, "1", "5")
        assert output.read_bytes() == expected
        run("unlock-max-skills", skills_source, output, "1")
        for tree_index in range(1, 6):
            struct.pack_into("<I", expected, 0x152368 + 0x7C + (tree_index - 1) * 4, 0)
            struct.pack_into("<I", expected, 0x152368 + 0x90 + (tree_index - 1) * 4, 5)
        assert output.read_bytes() == expected
        run("unlock-max-all-skills", skills_source, output)
        for flag in range(1, 5):
            bit = 0x2CDD + flag
            expected[0x50 + (bit >> 3)] |= 1 << (bit & 7)
        for tree_index in range(1, 6):
            struct.pack_into("<I", expected, 0x1524A0 + 0x7C + (tree_index - 1) * 4, 0)
            struct.pack_into("<I", expected, 0x1524A0 + 0x90 + (tree_index - 1) * 4, 5)
        assert output.read_bytes() == expected
        skill_bytes = output.read_bytes()
        run("unlock-max-all-skills", output, output)
        assert output.read_bytes() == skill_bytes and skills_source.read_bytes() == skills_original
        version8_source = root / "skills-version8.sav"
        version8 = bytearray(skills_original)
        struct.pack_into("<I", version8, 0, 8)
        version8_source.write_bytes(version8)
        assert all(not tree["CanEdit"] for tree in json.loads(run("skills", version8_source, "1")))
        for arguments in (("unlock-skill-tree", "1", "4"), ("unlock-max-skills", "1"),
                          ("unlock-max-all-skills",), ("max-skills", "1"), ("max-all-skills",)):
            run(arguments[0], version8_source, output, *arguments[1:], success=False)
            assert output.read_bytes() == skill_bytes and version8_source.read_bytes() == version8
        for tree_index in ("0", "6"):
            run("unlock-skill-tree", skills_source, output, "1", tree_index, success=False)
            assert output.read_bytes() == skill_bytes

        future = bytearray(skills_original)
        struct.pack_into("<4H", future, 0x152318, 1, 7, 14, 15)
        future[0x152330] = 4
        for character_id in (1, 7, 14, 15):
            struct.pack_into("<I", future, 0x152368 + (character_id - 1) * 0x138, 60)
        future_source = root / "future-skills.sav"
        future_source.write_bytes(future)
        assert json.loads(run("affinities", future_source)) == {"Supported": False, "MaximumPoints": 5000, "Pairs": []}
        run("max-all-affinity", future_source, output, success=False)
        run("affinity", future_source, output, "1", "7", "--points", "5000", success=False)
        assert output.read_bytes() == skill_bytes and future_source.read_bytes() == future
        for character_id in (1, 7, 14, 15):
            future_skills = json.loads(run("skills", future_source, character_id))
            if character_id in (1, 7):
                assert len(future_skills) == 5 and all(not tree["CanEdit"] for tree in future_skills)
            else:
                assert future_skills == []
            for arguments in (("skill-tree", "1", "--learned", "5"),
                              ("skill-tree", "1", "--sp", "0"),
                              ("max-skill-tree", "1"), ("max-skills",)):
                run(arguments[0], future_source, output, character_id, *arguments[1:], success=False)
                assert output.read_bytes() == skill_bytes
        run("max-all-skills", future_source, output, success=False)
        run("unlock-skill-tree", future_source, output, "1", "4", success=False)
        run("unlock-max-skills", future_source, output, "1", success=False)
        run("unlock-max-all-skills", future_source, output, success=False)
        assert output.read_bytes() == skill_bytes
        assert future_source.read_bytes() == future
        assert source.read_bytes() == original

        ambiguous = bytearray(original)
        ambiguous[0x152330] = 1
        source = root / "ambiguous.sav"
        source.write_bytes(ambiguous)
        assert json.loads(run("inspect", source))["Campaign"] == 2
        assert json.loads(run("--campaign", "future", "inspect", source))["Campaign"] == 1
        run("--campaign", "main", "character", source, root / "confirmed.sav", "1", "--coins", "1")
        run("--campaign", "future", "character", source, output, "1", "--coins", "1", success=False)
        run("--campaign", "main", "inspect", future_source, success=False)
        run("--campaign", "invalid", "inspect", source, success=False)
        run("character", source, output, "1", "--coins", "1", success=False)
        run("max-arts", source, output, "1", success=False)
        run("max-skills", source, output, "1", success=False)
        run("max-all-skills", source, output, success=False)
        run("unlock-max-all-skills", source, output, success=False)
        assert output.read_bytes() == skill_bytes
        assert source.read_bytes() == ambiguous
        equipment = bytearray(original)
        weapon = 0x3B10
        for index in range(3):
            offset = weapon + index * 0x30
            struct.pack_into("<5H", equipment, offset, index, 2, 15, 2, 1)
            equipment[offset + 0x10] = 1
            equipment[offset + 0x15] = 3
            struct.pack_into("<I", equipment, offset + 0x18, index | (3 << 16))
        struct.pack_into("<I", equipment, weapon + 0x24, 3297 | (1 << 16))
        struct.pack_into("<2H", equipment, 0x152368 + 0x28, 0, 2)
        struct.pack_into("<2H", equipment, 0x1524A0 + 0x28, 1, 2)
        for index in range(6):
            offset = 0x2C380 + index * 0x2C
            struct.pack_into("<5H", equipment, offset, index, 3, 0, 3, 1)
            equipment[offset + 0x10] = 1
            equipment[offset + 0x16] = 6
            struct.pack_into("<3H", equipment, offset + 0x1A, 1, 1, 100)
        equipment[0x2C380 + 5 * 0x2C + 0x19] = 1
        equipment_source = root / "equipment.sav"
        equipment_source.write_bytes(equipment)
        rows = json.loads(run("equipment", equipment_source, "1"))
        assert [row["Slot"] for row in rows] == ["Weapon", "Head", "Torso", "Arms", "Legs", "Feet"]
        assert rows[0]["Sockets"][0]["GemIndex"] == 0
        assert rows[0]["Sockets"][1]["FixedItemId"] == 3297
        assert not rows[0]["Sockets"][1]["CanEdit"]
        assert [gem["Index"] for gem in rows[0]["Sockets"][0]["AvailableGems"]] == [0, 3, 4]
        run("equipment-gem", equipment_source, output, "1", "Weapon", "1", "3")
        expected_equipment = bytearray(equipment)
        struct.pack_into("<I", expected_equipment, weapon + 0x18, 3 | (3 << 16))
        assert output.read_bytes() == expected_equipment
        for slot, socket, gem in (("Weapon", "1", "-1"), ("Weapon", "1", "1"),
                                  ("Weapon", "1", "2"), ("Weapon", "1", "5"),
                                  ("Weapon", "1", "499"), ("Weapon", "1", "500"),
                                  ("Weapon", "1", "1.5"), ("Weapon", "0", "3"),
                                  ("Weapon", "4", "3"), ("Weapon", "2", "3"),
                                  ("Head", "1", "3"), ("Unknown", "1", "3")):
            run("equipment-gem", equipment_source, output, "1", slot, socket, gem, success=False)
            assert output.read_bytes() == expected_equipment
        run("equipment-gem", equipment_source, output, "14", "Weapon", "1", "3", success=False)
        assert output.read_bytes() == expected_equipment
        run("equipment-gem", output, output, "1", "Weapon", "1", "none")
        struct.pack_into("<I", expected_equipment, weapon + 0x18, 0)
        assert output.read_bytes() == expected_equipment
        assert equipment_source.read_bytes() == equipment
        gems = json.loads(run("gems", equipment_source))
        assert len(gems) == 5 and all(gem["CanEdit"] for gem in gems)
        assert gems[0]["Strength"] == 100 and gems[0]["Chance"] == 0
        run("gem", equipment_source, output, "0", "--effect", "26", "--rank", "6", "--value", "150")
        expected_gem = bytearray(equipment)
        expected_gem[0x2C380 + 0x17] = 5
        struct.pack_into("<2H", expected_gem, 0x2C380 + 0x1C, 26, 150 | (25 << 8))
        assert output.read_bytes() == expected_gem
        run("max-gem", output, output, "0")
        struct.pack_into("<H", expected_gem, 0x2C380 + 0x1E, 6600)
        assert output.read_bytes() == expected_gem
        decoded = json.loads(run("gems", output))[0]
        assert decoded["Strength"] == 200 and decoded["Chance"] == 25 and decoded["HasValidValue"]
        for field, invalid_value in (("--value", "201"), ("--value", "149"), ("--value", "1.5"),
                                     ("--value", "-1"), ("--value", "4294967295"), ("--rank", "7"),
                                     ("--effect", "98"), ("--effect", "0"), ("--unknown", "1")):
            run("gem", output, output, "0", field, invalid_value, success=False)
            assert output.read_bytes() == expected_gem
        for invalid_index in ("5", "499", "500", "-1"):
            run("max-gem", equipment_source, output, invalid_index, success=False)
            assert output.read_bytes() == expected_gem
        run("gem", equipment_source, output, "0", "--value", "99", "--value", "98", success=False)
        assert output.read_bytes() == expected_gem
        assert equipment_source.read_bytes() == equipment
        switching = bytearray(equipment)
        struct.pack_into("<H", switching, weapon + 4, 2)
        struct.pack_into("<H", switching, weapon + 2 * 0x30 + 4, 2)
        switching_source = root / "switching.sav"
        switching_source.write_bytes(switching)
        rows = json.loads(run("equipment", switching_source, "1"))
        assert rows[0]["CanSwitch"]
        assert [item["Index"] for item in rows[0]["AvailableItems"]] == [0, 2]
        run("equip", switching_source, output, "1", "Weapon", "2")
        switched = bytearray(switching)
        struct.pack_into("<I", switched, 0x152368 + 0x28, 2 | (2 << 16))
        assert output.read_bytes() == switched
        for slot, index in (("Weapon", "-1"), ("Weapon", "1"), ("Weapon", "499"),
                            ("Weapon", "500"), ("Weapon", "1.5"), ("Unknown", "0"), ("Head", "2")):
            run("equip", switching_source, output, "1", slot, index, success=False)
            assert output.read_bytes() == switched
        run("equip", output, output, "1", "Weapon", "0")
        assert output.read_bytes() == switching
        assert switching_source.read_bytes() == switching
        inventory_source = root / "inventory.sav"
        inventory_source.write_bytes(original)
        inventory = json.loads(run("inventory", inventory_source, "Collectables"))
        assert inventory["Capacity"] == 500 and not inventory["Items"]
        item_id = inventory["Catalog"][0]["Id"]
        run("add-item", inventory_source, output, str(item_id), "--quantity", "5")
        added_item = bytearray(original)
        struct.pack_into("<5H", added_item, 0x31970, 0, 10, item_id, 10, 5)
        struct.pack_into("<I", added_item, 0x3197C, 1)
        added_item[0x31980] = 1
        struct.pack_into("<I", added_item, 0x46928, 1)
        assert output.read_bytes() == added_item
        run("item", output, output, "Collectables", "0", "--quantity", "8")
        struct.pack_into("<H", added_item, 0x31978, 8)
        assert output.read_bytes() == added_item
        run("max-items", output, output, "Collectables")
        struct.pack_into("<H", added_item, 0x31978, 99)
        assert output.read_bytes() == added_item
        for invalid in ("0", "100", "-1", "1.5", "4294967295"):
            run("item", output, output, "Collectables", "0", "--quantity", invalid, success=False)
            assert output.read_bytes() == added_item
        run("add-item", output, output, str(item_id), "--quantity", "1", success=False)
        run("max-items", output, output, "KeyItems", success=False)
        assert output.read_bytes() == added_item
        run("delete-item", output, output, "Collectables", "0")
        added_item[0x31980] = 0
        assert output.read_bytes() == added_item
        run("add-gem", equipment_source, output, "--effect", "26", "--rank", "6", "--value", "200")
        created_gem = bytearray(equipment)
        gem_offset = 0x2C380 + 6 * 44
        struct.pack_into("<5H", created_gem, gem_offset, 6, 3, 0, 3, 1)
        struct.pack_into("<I", created_gem, gem_offset + 12, 1)
        created_gem[gem_offset + 16] = 1
        created_gem[gem_offset + 22] = 6
        created_gem[gem_offset + 23] = 5
        struct.pack_into("<3H", created_gem, gem_offset + 26, 1, 26, 6600)
        struct.pack_into("<I", created_gem, 0x4690C, 1)
        assert output.read_bytes() == created_gem
        for index in ("0", "2", "5", "499", "-1"):
            run("delete-gem", output, output, index, success=False)
            assert output.read_bytes() == created_gem
        run("delete-gem", output, output, "6")
        created_gem[gem_offset + 16] = 0
        assert output.read_bytes() == created_gem
        assert inventory_source.read_bytes() == original
        assert not list(root.glob(".xbde-*.tmp"))
    print("CLI tests passed.")


if __name__ == "__main__":
    main()

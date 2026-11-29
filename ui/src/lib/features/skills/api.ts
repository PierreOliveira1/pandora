import { api } from '#lib/shared/api/client.ts';
import type { SkillChange, SkillFetch, SkillImport, SkillUpdates, SkillView } from './types.ts';

export function loadSkills(): Promise<SkillView[]> {
	return api.getSkills();
}

export function createSkill(
	name: string,
	description: string
): Promise<{ skill: SkillView; changes: SkillChange[] }> {
	return api.createSkill(name, description);
}

export function removeSkill(name: string): Promise<SkillChange[]> {
	return api.deleteSkill(name);
}

export function syncSkills(): Promise<SkillChange[]> {
	return api.syncSkills();
}

export function loadImportableSkills(): Promise<SkillImport[]> {
	return api.getImportableSkills();
}

export function importSkills(names: string[]): Promise<SkillChange[]> {
	return api.importSkills(names);
}

export function fetchSkills(source: string, ref?: string): Promise<SkillFetch> {
	return api.fetchSkills(source, ref);
}

export function installSkills(id: string, names: string[]): Promise<SkillChange[]> {
	return api.installSkills(id, names);
}

export function checkSkillUpdates(): Promise<SkillUpdates> {
	return api.checkSkillUpdates();
}

export function applySkillUpdates(id: string, names: string[]): Promise<SkillChange[]> {
	return api.applySkillUpdates(id, names);
}

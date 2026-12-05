import AsyncStorage from "@react-native-async-storage/async-storage";
import { ActiveSession } from "../types";

// Armazena apenas o ID do perfil localmente
// Todos os outros dados são sincronizados com a API

const KEYS = {
  PROFILE_ID: "@fittracker:profile_id",
  ACTIVE_SESSION: "@fittracker:active_session",
};

// Profile ID - armazenado localmente para identificar o usuário
export const saveProfileId = async (profileId: string): Promise<void> => {
  try {
    await AsyncStorage.setItem(KEYS.PROFILE_ID, profileId);
  } catch (error) {
    console.error("Error saving profile ID:", error);
    throw error;
  }
};

export const loadProfileId = async (): Promise<string | null> => {
  try {
    return await AsyncStorage.getItem(KEYS.PROFILE_ID);
  } catch (error) {
    console.error("Error loading profile ID:", error);
    return null;
  }
};

export const clearProfileId = async (): Promise<void> => {
  try {
    await AsyncStorage.removeItem(KEYS.PROFILE_ID);
  } catch (error) {
    console.error("Error clearing profile ID:", error);
    throw error;
  }
};

// Sessão em andamento - persistida a cada alteração para não perder nada
export const saveActiveSession = async (
  session: ActiveSession
): Promise<void> => {
  try {
    await AsyncStorage.setItem(KEYS.ACTIVE_SESSION, JSON.stringify(session));
  } catch (error) {
    console.error("Error saving active session:", error);
    throw error;
  }
};

export const loadActiveSession = async (): Promise<ActiveSession | null> => {
  try {
    const raw = await AsyncStorage.getItem(KEYS.ACTIVE_SESSION);
    return raw ? (JSON.parse(raw) as ActiveSession) : null;
  } catch (error) {
    console.error("Error loading active session:", error);
    return null;
  }
};

export const clearActiveSession = async (): Promise<void> => {
  try {
    await AsyncStorage.removeItem(KEYS.ACTIVE_SESSION);
  } catch (error) {
    console.error("Error clearing active session:", error);
    throw error;
  }
};

// Clear all data (logout)
export const clearAllData = async (): Promise<void> => {
  try {
    await AsyncStorage.multiRemove(Object.values(KEYS));
  } catch (error) {
    console.error("Error clearing data:", error);
    throw error;
  }
};

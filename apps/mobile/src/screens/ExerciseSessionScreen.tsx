import React, { useState, useEffect, useRef } from "react";
import {
  View,
  Text,
  StyleSheet,
  TouchableOpacity,
  Vibration,
  StatusBar,
  ScrollView,
  TextInput,
  Switch,
  Modal,
  Alert,
  KeyboardAvoidingView,
  Platform,
} from "react-native";
import { Ionicons } from "@expo/vector-icons";
import { useNavigation, useRoute, RouteProp } from "@react-navigation/native";
import { NativeStackNavigationProp } from "@react-navigation/native-stack";
import { LinearGradient } from "expo-linear-gradient";

import {
  useWorkoutSession,
  hasPlannedLoad,
} from "../context/WorkoutSessionContext";
import { useApp } from "../context/AppContext";
import {
  Button,
  EffortPicker,
  EFFORT_OPTIONS,
  LoadChangeIndicator,
} from "../components";
import { loadSuggestionsApi } from "../services/api";
import { colors, spacing, borderRadius, typography } from "../theme";
import { RootStackParamList } from "../navigation/types";
import {
  ExerciseEffort,
  LoadSuggestion,
  MUSCLE_GROUPS,
  SessionSet,
} from "../types";

type ExerciseSessionScreenNavigationProp = NativeStackNavigationProp<
  RootStackParamList,
  "ExerciseSession"
>;
type ExerciseSessionScreenRouteProp = RouteProp<
  RootStackParamList,
  "ExerciseSession"
>;

type SessionPhase = "exercising" | "resting";

// Repetições: inteiro >= 0 (0 é permitido). null = inválido
const parseReps = (text: string): number | null => {
  const trimmed = text.trim();
  return /^\d+$/.test(trimmed) ? parseInt(trimmed, 10) : null;
};

// Carga: vazio = peso corporal (null); aceita vírgula ou ponto; undefined = inválido
const parseLoad = (text: string): number | null | undefined => {
  const trimmed = text.trim().replace(",", ".");
  if (trimmed === "") return null;
  return /^\d+(\.\d+)?$/.test(trimmed) ? parseFloat(trimmed) : undefined;
};

const loadToText = (weight: number | null): string =>
  weight === null ? "" : String(weight);

const formatLoadLabel = (weight: number | null): string =>
  weight === null ? "peso corporal" : `${String(weight).replace(".", ",")} kg`;

const AUTO_RETURN_MS = 1500;

const INVALID_VALUES_MESSAGE =
  "Informe as repetições (número inteiro) e a carga (ex.: 22,5). Deixe a carga vazia para peso corporal.";

export const ExerciseSessionScreen: React.FC = () => {
  const navigation = useNavigation<ExerciseSessionScreenNavigationProp>();
  const route = useRoute<ExerciseSessionScreenRouteProp>();
  const { activeSession, recordSet, updateSet, setEffort } =
    useWorkoutSession();

  // O exercício vem sempre do snapshot da sessão, nunca do treino
  const exercise = activeSession?.exercises.find(
    (e) => e.exerciseId === route.params.exerciseId
  );
  const sets = exercise?.sets ?? [];
  const setsCount = sets.length;
  const plannedDone = exercise ? setsCount >= exercise.plannedSets : false;

  const [sessionPhase, setSessionPhase] = useState<SessionPhase>("exercising");
  const [restTimer, setRestTimer] = useState(0);
  const [addingExtra, setAddingExtra] = useState(false);

  const [repsText, setRepsText] = useState("");
  const [loadText, setLoadText] = useState("");
  const [toFailure, setToFailure] = useState(false);
  const [saving, setSaving] = useState(false);

  const [editingSet, setEditingSet] = useState<SessionSet | null>(null);
  const [editReps, setEditReps] = useState("");
  const [editLoad, setEditLoad] = useState("");
  const [editToFailure, setEditToFailure] = useState(false);
  const [editSaving, setEditSaving] = useState(false);

  // Retorno automático ao treino após a última série planejada
  const [returning, setReturning] = useState(false);
  const returnTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const mountedRef = useRef(true);

  // Esforço do exercício: pergunta após a última série planejada (com carga)
  // e pode ser reaberto pela tela de série concluída
  const [effortPickerVisible, setEffortPickerVisible] = useState(false);
  // Voltar ao treino sozinho quando o seletor, aberto após a última série, fechar
  const returnAfterEffortRef = useRef(false);
  // Saída antecipada: ao fechar o seletor, volta ao treino imediatamente
  const exitAfterEffortRef = useRef(false);

  useEffect(() => {
    mountedRef.current = true;
    return () => {
      mountedRef.current = false;
      if (returnTimerRef.current !== null) {
        clearTimeout(returnTimerRef.current);
        returnTimerRef.current = null;
      }
    };
  }, []);

  const exerciseId = exercise?.exerciseId;

  // Sugestão de carga aceita e ainda em vigor para este exercício
  const { profileId } = useApp();
  const sessionWorkoutId = activeSession?.workoutId;
  const [appliedSuggestion, setAppliedSuggestion] =
    useState<LoadSuggestion | null>(null);
  useEffect(() => {
    if (!profileId || !sessionWorkoutId || !exerciseId) return;
    let cancelled = false;
    loadSuggestionsApi
      .listApplied(profileId, sessionWorkoutId)
      .then((list) => {
        if (!cancelled) {
          setAppliedSuggestion(
            list.find((s) => s.exerciseId === exerciseId) ?? null
          );
        }
      })
      .catch(() => {
        // Indicador é opcional: falha é silenciosa
      });
    return () => {
      cancelled = true;
    };
  }, [profileId, sessionWorkoutId, exerciseId]);

  // Preenche os campos a cada série: valores do plano (carga vazia = peso
  // corporal). Em série extra não há plano, então parte da última série feita.
  useEffect(() => {
    if (!exercise) return;
    const last = exercise.sets[exercise.sets.length - 1];
    const isExtraNext = exercise.sets.length >= exercise.plannedSets;
    if (isExtraNext && last) {
      setRepsText(String(last.reps));
      setLoadText(loadToText(last.weight));
    } else {
      setRepsText(String(exercise.plannedReps));
      setLoadText(loadToText(exercise.plannedWeight));
    }
    setToFailure(false);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [exerciseId, setsCount]);

  // Contagem regressiva do descanso
  useEffect(() => {
    if (sessionPhase !== "resting") return;
    const interval = setInterval(() => {
      setRestTimer((prev) => Math.max(0, prev - 1));
    }, 1000);
    return () => clearInterval(interval);
  }, [sessionPhase]);

  // Fim do descanso
  useEffect(() => {
    if (sessionPhase === "resting" && restTimer <= 0) {
      Vibration.vibrate([0, 500, 200, 500, 200, 500]);
      setSessionPhase("exercising");
    }
  }, [sessionPhase, restTimer]);

  const formatTime = (seconds: number): string => {
    const mins = Math.floor(seconds / 60);
    const secs = seconds % 60;
    return `${mins.toString().padStart(2, "0")}:${secs.toString().padStart(2, "0")}`;
  };

  const getMuscleGroupColor = (muscleGroup: string) => {
    const group = MUSCLE_GROUPS.find((g) => g.key === muscleGroup);
    return group?.color || colors.primary;
  };

  const cancelAutoReturn = () => {
    returnAfterEffortRef.current = false;
    if (returnTimerRef.current !== null) {
      clearTimeout(returnTimerRef.current);
      returnTimerRef.current = null;
    }
    setReturning(false);
  };

  // Volta ao treino sozinho após ~1,5 s
  const startAutoReturn = () => {
    if (returnTimerRef.current !== null) {
      clearTimeout(returnTimerRef.current);
    }
    setReturning(true);
    returnTimerRef.current = setTimeout(() => {
      returnTimerRef.current = null;
      setReturning(false);
      navigation.goBack();
    }, AUTO_RETURN_MS);
  };

  const closeEffortPicker = () => {
    setEffortPickerVisible(false);
    if (exitAfterEffortRef.current) {
      exitAfterEffortRef.current = false;
      returnAfterEffortRef.current = false;
      if (mountedRef.current) navigation.goBack();
      return;
    }
    if (returnAfterEffortRef.current) {
      returnAfterEffortRef.current = false;
      if (mountedRef.current) startAutoReturn();
    }
  };

  const handleEffortSelect = async (effort: ExerciseEffort | null) => {
    if (!exercise) return;
    try {
      await setEffort(exercise.exerciseId, effort);
    } catch (err) {
      Alert.alert(
        "Não foi possível salvar o esforço",
        err instanceof Error ? err.message : "Tente novamente."
      );
    }
    closeEffortPicker();
  };

  const openEffortPicker = () => {
    cancelAutoReturn();
    setEffortPickerVisible(true);
  };

  const handleExit = () => {
    cancelAutoReturn();
    // Saindo com carga planejada, ao menos uma série e menos que o planejado,
    // sem esforço: pergunta o esforço antes de voltar
    if (exercise && hasPlannedLoad(exercise) && !exercise.effort) {
      const doneCount = exercise.sets.filter((s) => !s.isExtra).length;
      if (doneCount >= 1 && doneCount < exercise.plannedSets) {
        exitAfterEffortRef.current = true;
        setEffortPickerVisible(true);
        return;
      }
    }
    navigation.goBack();
  };

  const handleAddExtra = () => {
    cancelAutoReturn();
    setAddingExtra(true);
  };

  const handleCompleteSet = async () => {
    if (!exercise || saving) return;

    const reps = parseReps(repsText);
    const weight = parseLoad(loadText);
    if (reps === null || weight === undefined) {
      Alert.alert("Valores inválidos", INVALID_VALUES_MESSAGE);
      return;
    }

    const isExtra = plannedDone;
    setSaving(true);
    try {
      await recordSet(exercise.exerciseId, {
        plannedReps: isExtra ? null : exercise.plannedReps,
        plannedWeight: isExtra ? null : exercise.plannedWeight,
        reps,
        weight,
        toFailure,
        isExtra,
      });
      setAddingExtra(false);

      // Sem descanso depois da última série planejada
      const finishedPlanned = !isExtra && setsCount + 1 >= exercise.plannedSets;
      if (!finishedPlanned && exercise.restSeconds > 0) {
        setRestTimer(exercise.restSeconds);
        setSessionPhase("resting");
      }

      // Última série planejada: com carga planejada, pergunta o esforço antes
      // de voltar; sem carga, volta ao treino sozinho
      if (finishedPlanned && mountedRef.current) {
        if (hasPlannedLoad(exercise)) {
          returnAfterEffortRef.current = true;
          setEffortPickerVisible(true);
        } else {
          startAutoReturn();
        }
      }
    } catch (err) {
      Alert.alert(
        "Não foi possível registrar a série",
        err instanceof Error ? err.message : "Tente novamente."
      );
    } finally {
      setSaving(false);
    }
  };

  const handleSkipRest = () => {
    setSessionPhase("exercising");
  };

  const openEdit = (set: SessionSet) => {
    cancelAutoReturn();
    setEditingSet(set);
    setEditReps(String(set.reps));
    setEditLoad(loadToText(set.weight));
    setEditToFailure(set.toFailure);
  };

  const handleSaveEdit = async () => {
    if (!exercise || !editingSet || editSaving) return;

    const reps = parseReps(editReps);
    const weight = parseLoad(editLoad);
    if (reps === null || weight === undefined) {
      Alert.alert("Valores inválidos", INVALID_VALUES_MESSAGE);
      return;
    }

    setEditSaving(true);
    try {
      await updateSet(exercise.exerciseId, editingSet.setNumber, {
        reps,
        weight,
        toFailure: editToFailure,
      });
      setEditingSet(null);
    } catch (err) {
      Alert.alert(
        "Não foi possível corrigir a série",
        err instanceof Error ? err.message : "Tente novamente."
      );
    } finally {
      setEditSaving(false);
    }
  };

  if (!exercise) {
    return (
      <View style={styles.container}>
        <Text style={styles.errorText}>Exercício não encontrado</Text>
        <Button title="Voltar" onPress={handleExit} style={styles.errorButton} />
      </View>
    );
  }

  const exerciseColor = getMuscleGroupColor(exercise.muscleGroup);

  const exitButton = (
    <TouchableOpacity style={styles.exitButton} onPress={handleExit}>
      <Ionicons name="close" size={24} color="rgba(255,255,255,0.7)" />
    </TouchableOpacity>
  );

  const renderSetsList = () => {
    if (sets.length === 0) return null;
    return (
      <View style={styles.setsList}>
        <Text style={styles.setsListTitle}>Séries registradas</Text>
        {sets.map((set) => (
          <TouchableOpacity
            key={set.setNumber}
            style={styles.setRow}
            onPress={() => openEdit(set)}
            activeOpacity={0.7}
          >
            <Text style={styles.setRowNumber}>
              {set.isExtra ? `Extra ${set.setNumber}` : `Série ${set.setNumber}`}
            </Text>
            <Text style={styles.setRowDetails}>
              {set.reps} reps · {formatLoadLabel(set.weight)}
              {set.toFailure ? " · até a falha" : ""}
            </Text>
            <Ionicons name="pencil" size={16} color="rgba(255,255,255,0.7)" />
          </TouchableOpacity>
        ))}
      </View>
    );
  };

  const renderEditModal = () => (
    <Modal
      visible={editingSet !== null}
      transparent
      animationType="fade"
      onRequestClose={() => setEditingSet(null)}
    >
      <KeyboardAvoidingView
        style={styles.modalBackdrop}
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <View style={styles.modalCard}>
          <Text style={styles.modalTitle}>
            Corrigir série {editingSet?.setNumber}
          </Text>

          <View style={styles.modalRow}>
            <View style={styles.modalField}>
              <Text style={styles.modalLabel}>Repetições</Text>
              <TextInput
                style={styles.modalInput}
                value={editReps}
                onChangeText={setEditReps}
                keyboardType="number-pad"
                selectTextOnFocus
              />
            </View>
            <View style={styles.modalField}>
              <Text style={styles.modalLabel}>Carga (kg)</Text>
              <TextInput
                style={styles.modalInput}
                value={editLoad}
                onChangeText={setEditLoad}
                keyboardType="decimal-pad"
                placeholder="Corporal"
                placeholderTextColor={colors.textLight}
                selectTextOnFocus
              />
            </View>
          </View>

          <View style={styles.modalSwitchRow}>
            <Text style={styles.modalSwitchLabel}>Até a falha</Text>
            <Switch
              value={editToFailure}
              onValueChange={setEditToFailure}
              trackColor={{ true: colors.primary }}
            />
          </View>

          <View style={styles.modalActions}>
            <Button
              title="Cancelar"
              variant="ghost"
              onPress={() => setEditingSet(null)}
              disabled={editSaving}
            />
            <Button
              title="Salvar"
              onPress={handleSaveEdit}
              loading={editSaving}
            />
          </View>
        </View>
      </KeyboardAvoidingView>
    </Modal>
  );

  // Seletor de esforço: montado uma vez por estado da tela (descanso, série
  // ativa ou séries planejadas concluídas)
  const effortPicker = (
    <EffortPicker
      visible={effortPickerVisible}
      exerciseName={exercise.name}
      current={exercise.effort}
      onSelect={handleEffortSelect}
      onClose={closeEffortPicker}
    />
  );

  // Tela de descanso
  if (sessionPhase === "resting") {
    const progress =
      exercise.restSeconds > 0 ? (restTimer / exercise.restSeconds) * 100 : 0;
    const nextSet = setsCount + 1;

    return (
      <View style={styles.fullScreenContainer}>
        <StatusBar barStyle="light-content" />
        <LinearGradient
          colors={["#2d3436", "#1a1a2e"]}
          style={styles.restScreen}
        >
          <View style={styles.restContent}>
            <Text style={styles.restLabel}>DESCANSO</Text>

            <View style={styles.restTimerContainer}>
              <Text style={styles.restTimerText}>{formatTime(restTimer)}</Text>
              <View style={styles.progressBar}>
                <View
                  style={[styles.progressFill, { width: `${progress}%` }]}
                />
              </View>
            </View>

            <Text style={styles.nextSetText}>
              {nextSet <= exercise.plannedSets
                ? `Próxima: Série ${nextSet} de ${exercise.plannedSets}`
                : "Próxima: série extra, se quiser"}
            </Text>

            <TouchableOpacity style={styles.skipButton} onPress={handleSkipRest}>
              <Ionicons name="play-forward" size={20} color={colors.white} />
              <Text style={styles.skipButtonText}>Pular Descanso</Text>
            </TouchableOpacity>
          </View>

          {exitButton}
        </LinearGradient>
        {effortPicker}
      </View>
    );
  }

  // Séries planejadas feitas: volta sozinho só logo após a última série
  // planejada; ao reabrir, oferece série extra ou voltar
  if (plannedDone && !addingExtra) {
    return (
      <View style={styles.fullScreenContainer}>
        <StatusBar barStyle="light-content" />
        <LinearGradient
          colors={[exerciseColor, "#1a1a2e"]}
          style={styles.exerciseScreen}
        >
          <ScrollView
            contentContainerStyle={styles.scrollContent}
            showsVerticalScrollIndicator={false}
          >
            <Text style={styles.exerciseLabel}>EXERCÍCIO</Text>
            <Text style={styles.exerciseName}>{exercise.name}</Text>

            <View style={styles.doneBlock}>
              <Ionicons
                name={exercise.plannedSets > 0 ? "checkmark-circle" : "add-circle"}
                size={64}
                color={colors.white}
              />
              <Text style={styles.doneTitle}>
                {exercise.plannedSets > 0
                  ? "Séries planejadas concluídas"
                  : "Sem séries planejadas"}
              </Text>
              <Text style={styles.doneSubtitle}>
                {setsCount} {setsCount === 1 ? "série registrada" : "séries registradas"}
              </Text>
              {returning && (
                <Text style={styles.doneSubtitle}>Voltando ao treino…</Text>
              )}
            </View>

            {hasPlannedLoad(exercise) && (
              <TouchableOpacity
                style={styles.effortButton}
                onPress={openEffortPicker}
                activeOpacity={0.7}
                accessibilityLabel="Esforço do exercício"
              >
                <Text style={styles.effortButtonLabel}>Esforço do exercício</Text>
                <Text style={styles.effortButtonValue}>
                  {EFFORT_OPTIONS.find((o) => o.key === exercise.effort)?.label ??
                    "Não informado"}
                </Text>
                <Ionicons name="pencil" size={16} color="rgba(255,255,255,0.7)" />
              </TouchableOpacity>
            )}

            <View style={styles.actions}>
              <TouchableOpacity
                style={styles.extraButton}
                onPress={handleAddExtra}
              >
                <Text style={styles.extraButtonText}>+ Série extra</Text>
              </TouchableOpacity>
              <Button
                title="Voltar ao treino"
                size="lg"
                fullWidth
                onPress={handleExit}
              />
            </View>

            {renderSetsList()}
          </ScrollView>
          {exitButton}
        </LinearGradient>
        {renderEditModal()}
        {effortPicker}
      </View>
    );
  }

  // Tela de série ativa
  const isExtraSet = plannedDone;
  const currentSet = setsCount + 1;

  return (
    <KeyboardAvoidingView
      style={styles.fullScreenContainer}
      behavior={Platform.OS === "ios" ? "padding" : undefined}
    >
      <StatusBar barStyle="light-content" />
      <LinearGradient
        colors={[exerciseColor, "#1a1a2e"]}
        style={styles.exerciseScreen}
      >
        <ScrollView
          contentContainerStyle={styles.scrollContent}
          keyboardShouldPersistTaps="handled"
          showsVerticalScrollIndicator={false}
        >
          <Text style={styles.exerciseLabel}>EXERCÍCIO</Text>
          <Text style={styles.exerciseName}>{exercise.name}</Text>
          {appliedSuggestion &&
            !isExtraSet &&
            exercise.plannedWeight === appliedSuggestion.suggestedWeight && (
            <LoadChangeIndicator suggestion={appliedSuggestion} light />
          )}

          <View style={styles.setInfo}>
            <Text style={styles.setNumber}>
              {isExtraSet ? `Série extra ${currentSet}` : `Série ${currentSet}`}
            </Text>
            {!isExtraSet && (
              <Text style={styles.setTotal}>de {exercise.plannedSets}</Text>
            )}
          </View>

          <View style={styles.inputsRow}>
            <View style={styles.inputBlock}>
              <TextInput
                style={styles.bigInput}
                value={repsText}
                onChangeText={setRepsText}
                keyboardType="number-pad"
                selectTextOnFocus
                maxLength={4}
              />
              <Text style={styles.inputLabel}>repetições</Text>
            </View>
            <View style={styles.inputBlock}>
              <TextInput
                style={styles.bigInput}
                value={loadText}
                onChangeText={setLoadText}
                keyboardType="decimal-pad"
                placeholder="—"
                placeholderTextColor="rgba(255,255,255,0.4)"
                selectTextOnFocus
                maxLength={7}
              />
              <Text style={styles.inputLabel}>
                {loadText.trim() === "" ? "peso corporal" : "kg"}
              </Text>
            </View>
          </View>

          <View style={styles.failureRow}>
            <Text style={styles.failureLabel}>Até a falha</Text>
            <Switch
              value={toFailure}
              onValueChange={setToFailure}
              trackColor={{ true: colors.primary }}
            />
          </View>

          <View style={styles.actions}>
            <Button
              title="Série concluída"
              size="lg"
              fullWidth
              loading={saving}
              onPress={handleCompleteSet}
              icon={<Ionicons name="checkmark" size={22} color={colors.white} />}
            />
          </View>

          {renderSetsList()}
        </ScrollView>
        {exitButton}
      </LinearGradient>
      {renderEditModal()}
      {effortPicker}
    </KeyboardAvoidingView>
  );
};

const styles = StyleSheet.create({
  container: {
    flex: 1,
    backgroundColor: colors.background,
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.lg,
  },
  fullScreenContainer: {
    flex: 1,
  },
  errorText: {
    fontSize: typography.lg,
    color: colors.error,
  },
  errorButton: {
    minWidth: 160,
  },
  // Exercise Screen
  exerciseScreen: {
    flex: 1,
  },
  scrollContent: {
    flexGrow: 1,
    alignItems: "center",
    justifyContent: "center",
    paddingTop: 110,
    paddingBottom: spacing.xxl,
    paddingHorizontal: spacing.lg,
  },
  exerciseLabel: {
    fontSize: typography.sm,
    color: "rgba(255,255,255,0.6)",
    letterSpacing: 2,
    marginBottom: spacing.sm,
  },
  exerciseName: {
    fontSize: typography.xxxl,
    fontWeight: typography.bold,
    color: colors.white,
    textAlign: "center",
    marginBottom: spacing.lg,
  },
  setInfo: {
    flexDirection: "row",
    alignItems: "baseline",
    gap: spacing.sm,
    marginBottom: spacing.lg,
  },
  setNumber: {
    fontSize: typography.xxl,
    fontWeight: typography.bold,
    color: colors.white,
  },
  setTotal: {
    fontSize: typography.lg,
    color: "rgba(255,255,255,0.7)",
  },
  inputsRow: {
    flexDirection: "row",
    gap: spacing.lg,
    marginBottom: spacing.lg,
  },
  inputBlock: {
    alignItems: "center",
  },
  bigInput: {
    minWidth: 120,
    fontSize: 56,
    fontWeight: typography.bold,
    color: colors.white,
    textAlign: "center",
    backgroundColor: "rgba(255,255,255,0.12)",
    borderRadius: borderRadius.lg,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
  },
  inputLabel: {
    fontSize: typography.md,
    color: "rgba(255,255,255,0.7)",
    marginTop: spacing.xs,
  },
  failureRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    marginBottom: spacing.lg,
  },
  failureLabel: {
    fontSize: typography.lg,
    fontWeight: typography.semibold,
    color: colors.white,
  },
  actions: {
    alignSelf: "stretch",
    gap: spacing.md,
  },
  doneBlock: {
    alignItems: "center",
    gap: spacing.sm,
    marginBottom: spacing.xl,
  },
  doneTitle: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    color: colors.white,
    textAlign: "center",
  },
  doneSubtitle: {
    fontSize: typography.md,
    color: "rgba(255,255,255,0.7)",
  },
  extraButton: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "center",
    gap: spacing.sm,
    paddingVertical: spacing.md,
    borderRadius: borderRadius.lg,
    borderWidth: 2,
    borderColor: "rgba(255,255,255,0.6)",
  },
  extraButtonText: {
    fontSize: typography.lg,
    fontWeight: typography.semibold,
    color: colors.white,
  },
  effortButton: {
    alignSelf: "stretch",
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    backgroundColor: "rgba(255,255,255,0.12)",
    borderRadius: borderRadius.md,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.md,
    marginBottom: spacing.md,
  },
  effortButtonLabel: {
    fontSize: typography.md,
    fontWeight: typography.bold,
    color: colors.white,
  },
  effortButtonValue: {
    flex: 1,
    fontSize: typography.sm,
    color: "rgba(255,255,255,0.8)",
    textAlign: "right",
  },
  setsList: {
    alignSelf: "stretch",
    marginTop: spacing.xl,
    gap: spacing.sm,
  },
  setsListTitle: {
    fontSize: typography.sm,
    color: "rgba(255,255,255,0.6)",
    letterSpacing: 1,
    marginBottom: spacing.xs,
  },
  setRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.md,
    backgroundColor: "rgba(255,255,255,0.12)",
    borderRadius: borderRadius.md,
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.md,
  },
  setRowNumber: {
    fontSize: typography.md,
    fontWeight: typography.bold,
    color: colors.white,
  },
  setRowDetails: {
    flex: 1,
    fontSize: typography.sm,
    color: "rgba(255,255,255,0.8)",
  },
  exitButton: {
    position: "absolute",
    top: 60,
    right: 20,
    width: 44,
    height: 44,
    borderRadius: borderRadius.full,
    backgroundColor: "rgba(255,255,255,0.1)",
    alignItems: "center",
    justifyContent: "center",
  },
  // Rest Screen
  restScreen: {
    flex: 1,
    justifyContent: "center",
    alignItems: "center",
  },
  restContent: {
    alignItems: "center",
  },
  restLabel: {
    fontSize: typography.lg,
    color: "rgba(255,255,255,0.6)",
    letterSpacing: 3,
    marginBottom: spacing.xl,
  },
  restTimerContainer: {
    alignItems: "center",
    marginBottom: spacing.xl,
  },
  restTimerText: {
    fontSize: 80,
    fontWeight: typography.bold,
    color: colors.white,
    marginBottom: spacing.lg,
  },
  progressBar: {
    width: 200,
    height: 8,
    backgroundColor: "rgba(255,255,255,0.2)",
    borderRadius: borderRadius.full,
    overflow: "hidden",
  },
  progressFill: {
    height: "100%",
    backgroundColor: colors.primary,
    borderRadius: borderRadius.full,
  },
  nextSetText: {
    fontSize: typography.md,
    color: "rgba(255,255,255,0.7)",
    marginBottom: spacing.xl,
  },
  skipButton: {
    flexDirection: "row",
    alignItems: "center",
    gap: spacing.sm,
    backgroundColor: "rgba(255,255,255,0.15)",
    paddingVertical: spacing.md,
    paddingHorizontal: spacing.lg,
    borderRadius: borderRadius.full,
  },
  skipButtonText: {
    fontSize: typography.md,
    color: colors.white,
    fontWeight: typography.medium,
  },
  // Edit modal
  modalBackdrop: {
    flex: 1,
    backgroundColor: "rgba(0,0,0,0.5)",
    alignItems: "center",
    justifyContent: "center",
    padding: spacing.lg,
  },
  modalCard: {
    alignSelf: "stretch",
    backgroundColor: colors.surface,
    borderRadius: borderRadius.xl,
    padding: spacing.lg,
    gap: spacing.md,
  },
  modalTitle: {
    fontSize: typography.xl,
    fontWeight: typography.bold,
    color: colors.textPrimary,
  },
  modalRow: {
    flexDirection: "row",
    gap: spacing.md,
  },
  modalField: {
    flex: 1,
    gap: spacing.xs,
  },
  modalLabel: {
    fontSize: typography.sm,
    color: colors.textSecondary,
  },
  modalInput: {
    fontSize: typography.xl,
    fontWeight: typography.semibold,
    color: colors.textPrimary,
    backgroundColor: colors.surfaceSecondary,
    borderRadius: borderRadius.md,
    paddingVertical: spacing.sm,
    paddingHorizontal: spacing.md,
  },
  modalSwitchRow: {
    flexDirection: "row",
    alignItems: "center",
    justifyContent: "space-between",
  },
  modalSwitchLabel: {
    fontSize: typography.md,
    fontWeight: typography.medium,
    color: colors.textPrimary,
  },
  modalActions: {
    flexDirection: "row",
    justifyContent: "flex-end",
    gap: spacing.sm,
  },
});
